// Package notifications shows people what happened, and emails what they haven't read. platform/care writes them.
package notifications

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/notification"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	DB  *ent.Client
	Now func() time.Time
	// Mailer is for SendEmails.
	Mailer *mailer.Sender
}

func (f *Feature) Register(grp *huma.Group) {
	rest.Add(grp, "Notifications", "notifications-list", http.MethodGet, "/me/notifications", "List my notifications", 200, f.list)
	rest.Add(grp, "Notifications", "notifications-read", http.MethodPut, "/me/notifications/{id}/read", "Mark a notification as read", 204, f.read)
}

type NotificationDTO struct {
	ID        uuid.UUID  `json:"id"`
	Type      string     `json:"type" doc:"Such as roadmap.approved, to open the right screen"`
	Title     string     `json:"title"`
	Body      string     `json:"body" doc:"Never names a diagnosis, an exercise or a result"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type notificationsBody struct {
	Notifications []NotificationDTO `json:"notifications" doc:"Newest first"`
	UnreadCount   int               `json:"unread_count"`
	NextCursor    *string           `json:"next_cursor"`
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, in *struct{ rest.Page }) (*rest.Body[notificationsBody], error) {
	mine := notification.AccountIDEQ(acc.ID)
	unread, err := f.DB.Notification.Query().Where(mine, notification.ReadAtIsNil()).Count(ctx)
	if err != nil {
		return nil, err
	}
	query := f.DB.Notification.Query().Where(mine).Order(ent.Desc(notification.FieldID)).Limit(in.Limit + 1)
	if cursor, ok := in.After(); ok {
		query.Where(notification.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(n *ent.Notification) uuid.UUID { return n.ID })
	out := make([]NotificationDTO, len(rows))
	for i, n := range rows {
		out[i] = NotificationDTO{ID: n.ID, Type: n.Type, Title: n.Title, Body: n.Body, ReadAt: n.ReadAt, CreatedAt: n.CreatedAt}
	}
	return rest.OK(notificationsBody{out, unread, next})
}

func (f *Feature) read(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	mine := f.DB.Notification.Query().Where(notification.IDEQ(in.ID), notification.AccountIDEQ(acc.ID))
	n, err := mine.Only(ctx)
	// Reading it again keeps when it was first read.
	if err != nil || n.ReadAt != nil {
		return nil, err
	}
	return nil, n.Update().Where(notification.ReadAtIsNil()).SetReadAt(f.Now()).Exec(ctx)
}
