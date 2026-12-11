package service

import (
	"context"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

// audience mirrors chat visibility: project chats reach registered members
// plus administrators, while loose chats reach every registered user.
type audience struct {
	members MemberLister
	users   UserLister
}

// recipients returns the normalized emails of everyone who may see the chat,
// each once.
func (a audience) recipients(
	ctx context.Context,
	meta chatservice.Meta,
) ([]string, error) {
	users, err := a.registeredUsers(ctx)
	if err != nil {
		return nil, err
	}
	if meta.ProjectID == "" {
		return userEmails(users), nil
	}

	// Notification fan-out runs from background work with no authenticated
	// actor; it reads the member list on the system's behalf.
	members, err := a.members.ListAccess(
		coreaccess.ContextWithSystemActor(ctx), projectservice.ID(meta.ProjectID),
	)
	if err != nil {
		return nil, err
	}
	active := make(map[string]userservice.User, len(users))
	for _, u := range users {
		active[userservice.NormalizeEmail(u.Email)] = u
	}
	recipients := make([]string, 0, len(members)+len(users))
	seen := make(map[string]struct{}, len(members)+len(users))
	for _, member := range members {
		email := userservice.NormalizeEmail(member)
		if _, registered := active[email]; !registered {
			continue
		}
		recipients = appendUniqueEmail(recipients, seen, email)
	}
	for _, u := range users {
		if u.Role == user.RoleAdmin {
			recipients = appendUniqueEmail(recipients, seen, u.Email)
		}
	}
	return recipients, nil
}

// registeredUsers lists every registered user, or nobody when no user
// directory is wired.
func (a audience) registeredUsers(ctx context.Context) ([]userservice.User, error) {
	if a.users == nil {
		return nil, nil
	}
	return a.users.List(ctx)
}

// userEmails returns the normalized email of each user.
func userEmails(users []userservice.User) []string {
	emails := make([]string, 0, len(users))
	for _, u := range users {
		emails = append(emails, userservice.NormalizeEmail(u.Email))
	}
	return emails
}

// appendUniqueEmail appends the normalized email unless it is blank or
// already in seen, which it records.
func appendUniqueEmail(emails []string, seen map[string]struct{}, email string) []string {
	email = userservice.NormalizeEmail(email)
	if email == "" {
		return emails
	}
	if _, exists := seen[email]; exists {
		return emails
	}
	seen[email] = struct{}{}
	return append(emails, email)
}
