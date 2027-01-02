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

// mailbox limits reads to Inbox and Sent, and moves to known destinations.
type mailbox struct {
	*imapclient.Client
	sent, archive, trash string
}

// discoverFolders prefers provider special-use attributes to existing folders
// with common names. The caller cannot supply a destination.
func (m *mailbox) discoverFolders() {
	boxes, err := m.List("", "*", nil).Collect()
	if err != nil {
		return
	}
	var sent, archive, trash string
	for _, box := range boxes {
		if slices.Contains(box.Attrs, imap.MailboxAttrNoSelect) || strings.EqualFold(box.Mailbox, "INBOX") {
			continue
		}
		switch {
		case slices.Contains(box.Attrs, imap.MailboxAttrSent):
			m.sent = box.Mailbox
		case slices.Contains(box.Attrs, imap.MailboxAttrArchive):
			m.archive = box.Mailbox
		case slices.Contains(box.Attrs, imap.MailboxAttrTrash):
			m.trash = box.Mailbox
		default:
			switch strings.ToLower(box.Mailbox) {
			case "sent", "sent items", "sent messages", "inbox.sent", "inbox/sent":
				sent = box.Mailbox
			case "archive", "inbox.archive", "inbox/archive":
				archive = box.Mailbox
			case "trash", "deleted items", "inbox.trash", "inbox/trash":
				trash = box.Mailbox
			}
		}
	}
	if m.sent == "" {
		m.sent = sent
	}
	if m.archive == "" {
		m.archive = archive
	}
	if m.trash == "" {
		m.trash = trash
	}
}

// move acts on a single existing UID. Require native MOVE so the client
// never emulates it with COPY, flag changes and a mailbox-wide EXPUNGE.
func (m *mailbox) move(in api.MailRequest) error {
	dest := m.archive
	if in.Action == "trash" {
		dest = m.trash
	}
	if in.UID == 0 || in.Validity == 0 || in.Folder != "INBOX" || dest == "" || !m.Caps().Has(imap.CapMove) {
		return api.ErrMailUnavailable
	}
	info, err := m.Select("INBOX", nil).Wait()
	if err != nil || info.UIDValidity != in.Validity {
		return api.ErrMailUnavailable
	}
	uid := imap.UID(in.UID)
	set := imap.UIDSetNum(uid)
	found, err := m.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{set}, NotFlag: []imap.Flag{imap.FlagDeleted}}, nil).Wait()
	if err != nil {
		return api.ErrMailUnavailable
	}
	matches, ok := found.All.(imap.UIDSet)
	if !ok || !slices.Equal(matches, set) {
		return api.ErrMailUnavailable
	}
	_, err = m.Move(set, dest).Wait()
	return err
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

// message fetches a single UID without searching the user's other folders.
// Resolve every requested part against this message's current BODYSTRUCTURE.
func (m *mailbox) message(in api.MailRequest) ([]api.MailMessage, error) {
	if in.UID == 0 || in.Validity == 0 || in.Folder == "" || in.Folder != "INBOX" && in.Folder != m.sent || len(in.Section) > 24 {
		return nil, api.ErrMailUnavailable
	}
	info, err := m.Select(in.Folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil || info.UIDValidity != in.Validity {
		return nil, api.ErrMailUnavailable
	}
	set := imap.UIDSetNum(imap.UID(in.UID))
	header := &imap.FetchItemBodySection{Peek: true, Specifier: imap.PartSpecifierHeader,
		HeaderFields: []string{"From", "To", "Subject", "Reply-To", "Message-ID", "References", "In-Reply-To"},
		Partial:      &imap.SectionPartial{Size: 64 << 10}}
	meta, err := m.Fetch(set, &imap.FetchOptions{UID: true, Flags: true, InternalDate: true, BodyStructure: &imap.FetchItemBodyStructure{Extended: true}, BodySection: []*imap.FetchItemBodySection{header}}).Collect()
	if err != nil || len(meta) != 1 || !set.Contains(meta[0].UID) || meta[0].BodyStructure == nil {
		return nil, api.ErrMailUnavailable
	}
	row := meta[0]
	msg := api.MailMessage{Folder: in.Folder, UID: in.UID, Validity: in.Validity, Date: row.InternalDate, Unread: !slices.Contains(row.Flags, imap.FlagSeen), Raw: row.FindBodySection(header)}
	if len(msg.Raw) > 64<<10 {
		return nil, api.ErrMailUnavailable
	}
	sections, indices := messageSections(&msg, row.BodyStructure, in.Section)
	if len(in.Section) > 0 && len(sections) != 1 {
		return nil, api.ErrMailUnavailable
	}
	if len(sections) == 0 {
		return []api.MailMessage{msg}, nil
	}
	bodies, err := m.Fetch(set, &imap.FetchOptions{UID: true, BodySection: sections}).Collect()
	if err != nil || len(bodies) != 1 || !set.Contains(bodies[0].UID) {
		return nil, api.ErrMailUnavailable
	}
	for i, section := range sections {
		part := &msg.Parts[indices[i]]
		part.Data = bodies[0].FindBodySection(section)
		part.Truncated = uint32(len(part.Data)) < part.Size
		if int64(len(part.Data)) > section.Partial.Size || len(in.Section) > 0 && part.Truncated {
			return nil, api.ErrMailUnavailable
		}
	}
	return []api.MailMessage{msg}, nil
}

// messageSections indexes MIME leaves and chooses at most one alternative of
// each text format. Attachments stay on the server until requested by section.
func messageSections(msg *api.MailMessage, tree imap.BodyStructure, requested []int) ([]*imap.FetchItemBodySection, []int) {
	var sections []*imap.FetchItemBodySection
	var indices []int
	seen := map[string]bool{}
	tree.Walk(func(path []int, structure imap.BodyStructure) bool {
		if len(path) > 24 || len(msg.Parts) >= 128 {
			msg.Truncated = true
			return false
		}
		leaf, ok := structure.(*imap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		if len(requested) > 0 && !slices.Equal(path, requested) {
			return true
		}
		kind := leaf.MediaType()
		disp := leaf.Disposition()
		file := disp != nil && strings.EqualFold(disp.Value, "attachment") || leaf.Filename() != ""
		part := api.MailPart{Section: slices.Clone(path), MediaType: kind, Encoding: leaf.Encoding, Charset: leaf.Params["charset"], Filename: leaf.Filename(), ContentID: leaf.ID, Size: leaf.Size, Attachment: file}
		msg.Parts = append(msg.Parts, part)
		limit := int64(512 << 10)
		if len(requested) > 0 {
			limit = 12 << 20
			if int64(part.Size) > limit {
				return false
			}
		} else if file || kind != "text/plain" && kind != "text/html" || seen[kind] {
			return true
		}
		seen[kind] = true
		indices = append(indices, len(msg.Parts)-1)
		sections = append(sections, &imap.FetchItemBodySection{Part: part.Section, Peek: true, Partial: &imap.SectionPartial{Size: limit}})
		return true
	})
	return sections, indices
}
