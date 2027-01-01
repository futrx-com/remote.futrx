package mail

import (
	"bufio"
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/mail"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// mailbox confines operations to Inbox and the provider's Sent folder.
type mailbox struct {
	*imapclient.Client
	sent string
}

// sentName prefers the special-use attribute over common folder names.
func (m *mailbox) sentName() string {
	boxes, err := m.List("", "*", nil).Collect()
	if err != nil {
		return ""
	}
	var fallback string
	for _, box := range boxes {
		if slices.Contains(box.Attrs, imap.MailboxAttrSent) {
			return box.Mailbox
		}
		switch strings.ToLower(box.Mailbox) {
		case "sent", "sent items", "sent messages", "inbox.sent", "inbox/sent":
			fallback = box.Mailbox
		}
	}
	return fallback
}

// appendSent stores a read copy after successful submission.
func (m *mailbox) appendSent(raw []byte) bool {
	if m.sent == "" {
		return false
	}
	cmd := m.Append(m.sent, int64(len(raw)), &imap.AppendOptions{Time: time.Now(), Flags: []imap.Flag{imap.FlagSeen}})
	if _, err := cmd.Write(raw); err != nil {
		return false
	}
	if cmd.Close() != nil {
		return false
	}
	_, err := cmd.Wait()
	return err == nil
}

// list searches the newest 40 matches per folder and leaves flags unchanged.
func (m *mailbox) list(in api.MailRequest) ([]api.MailMessage, error) {
	folders := []string{"INBOX"}
	if in.Sent {
		if m.sent == "" {
			return nil, api.ErrMailUnavailable
		}
		folders = []string{m.sent}
	} else if in.Query != "" && m.sent != "" {
		folders = append(folders, m.sent)
	}
	search := &imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagDeleted}}
	if in.Query != "" {
		search.Text = []string{in.Query}
	}
	var results []api.MailMessage
	for _, folder := range folders {
		rows, err := m.find(folder, search, 40, 8192)
		if err != nil {
			return nil, err
		}
		results = append(results, rows...)
	}
	return results, nil
}

// find bounds both the number of messages and requested bytes.
func (m *mailbox) find(folder string, filter *imap.SearchCriteria, count int, limit int64) ([]api.MailMessage, error) {
	info, err := m.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, err
	}
	matches, err := m.UIDSearch(filter, nil).Wait()
	if err != nil {
		return nil, err
	}
	// Walk UID ranges from the end without expanding the entire mailbox.
	ranges, _ := matches.All.(imap.UIDSet)
	var set imap.UIDSet
	for i := len(ranges) - 1; i >= 0 && count > 0; i-- {
		r := ranges[i]
		if r.Start == 0 || r.Stop < r.Start {
			return nil, api.ErrMailUnavailable
		}
		for uid := r.Stop; uid >= r.Start && count > 0; uid-- {
			set.AddNum(uid)
			count--
		}
	}
	if len(set) == 0 {
		return nil, nil
	}
	return m.read(folder, info.UIDValidity, set, limit)
}

// read uses PEEK so displaying a conversation cannot mark it read.
func (m *mailbox) read(folder string, validity uint32, set imap.UIDSet, limit int64) ([]api.MailMessage, error) {
	section := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: limit}}
	fetch := m.Fetch(set, &imap.FetchOptions{UID: true, InternalDate: true, Flags: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{section}})
	defer fetch.Close()
	var rows []api.MailMessage
	for item := fetch.Next(); item != nil; item = fetch.Next() {
		row, err := item.Collect()
		if err != nil {
			return nil, err
		}
		raw := row.FindBodySection(section)
		if row.UID == 0 || !set.Contains(row.UID) || len(raw) == 0 {
			continue
		}
		if int64(len(raw)) > limit || len(rows) >= 40 {
			return nil, api.ErrMailUnavailable
		}
		rows = append(rows, api.MailMessage{UID: uint32(row.UID), Validity: validity, Folder: folder, Date: row.InternalDate, Unread: !slices.Contains(row.Flags, imap.FlagSeen), Truncated: row.RFC822Size > limit, Raw: raw})
	}
	return rows, fetch.Close()
}

// ids extracts only threading headers, leaving message rendering to the app.
func ids(raw []byte) (string, []string) {
	reader, err := mail.CreateReader(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		return "", nil
	}
	defer reader.Close()
	h := reader.Header
	id, _ := h.MessageID()
	references, _ := h.MsgIDList("References")
	if len(references) == 0 {
		references, _ = h.MsgIDList("In-Reply-To")
	}
	return id, references
}

// thread verifies the exact focused UID and joins only matching message IDs.
func (m *mailbox) thread(in api.MailRequest) ([]api.MailMessage, error) {
	if in.UID == 0 || in.Validity == 0 || in.Folder == "" || in.Folder != "INBOX" && in.Folder != m.sent {
		return nil, api.ErrMailUnavailable
	}
	info, err := m.Select(in.Folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil || info.UIDValidity != in.Validity {
		return nil, api.ErrMailUnavailable
	}
	rows, err := m.read(in.Folder, in.Validity, imap.UIDSetNum(imap.UID(in.UID)), 256<<10)
	if err != nil || len(rows) != 1 {
		return nil, api.ErrMailUnavailable
	}
	root, refs := ids(rows[0].Raw)
	if len(refs) > 0 {
		root = refs[0]
	}
	if root == "" || len(root) > 500 || strings.ContainsAny(root, "\r\n\x00") {
		return rows, nil
	}
	header := func(name string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: name, Value: "<" + root + ">"}}}
	}
	replies := imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{header("References"), header("In-Reply-To")}}}
	query := imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{header("Message-ID"), replies}}, NotFlag: []imap.Flag{imap.FlagDeleted}}
	for _, folder := range []string{"INBOX", m.sent} {
		if folder == "" {
			continue
		}
		others, err := m.find(folder, &query, 20, 256<<10)
		if err != nil {
			return nil, err
		}
		for _, row := range others {
			if row.Folder == in.Folder && row.UID == in.UID {
				continue
			}
			id, refs := ids(row.Raw)
			if id == root || slices.Contains(refs, root) {
				rows = append(rows, row)
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b api.MailMessage) int { return a.Date.Compare(b.Date) })
	return rows, nil
}
