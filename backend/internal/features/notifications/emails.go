package notifications

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/notification"
	"preludehealth/backend/internal/platform/mailer"
)

const (
	// An older notice is no longer news. Resend also forgets a message's key after 24 hours.
	emailWithin = 24 * time.Hour
	// Resend refuses more than a few requests a second.
	betweenEmails = 500 * time.Millisecond
	emailsPerRun  = 100
)

// SendEmails emails each notice that nobody has read yet, to accounts with a verified email that may sign in. Only the title leaves the
// application. A failed email stops the run, and the next one tries again.
func (f *Feature) SendEmails(ctx context.Context) error {
	waiting, err := f.DB.Notification.Query().Where(
		notification.EmailedAtIsNil(), notification.ReadAtIsNil(), notification.CreatedAtGT(f.Now().Add(-emailWithin)),
		notification.HasAccountWith(account.EmailVerifiedAtNotNil(), account.StatusEQ(account.StatusActive)),
	).WithAccount().Order(ent.Asc(notification.FieldCreatedAt, notification.FieldID)).Limit(emailsPerRun).All(ctx)
	if err != nil {
		return err
	}
	for i, n := range waiting {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(betweenEmails):
			}
		}
		err := f.Mailer.Send(ctx, mailer.Message{
			To: n.Edges.Account.Email, Subject: n.Title, Key: "notification/" + n.ID.String(),
			Text: n.Title + ".\n\nMở ứng dụng PreludeHealth để xem chi tiết.",
		})
		if errors.Is(err, mailer.ErrRejected) {
			// Marked as emailed below, or it would hold up every notice after it.
			slog.WarnContext(ctx, "a notice can't be emailed", "notification_id", n.ID, "err", err)
		} else if err != nil {
			return err
		}
		if err := n.Update().SetEmailedAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}
