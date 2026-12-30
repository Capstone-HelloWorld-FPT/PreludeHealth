package delegations

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/headdelegation"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// longAbsenceDays is from when a stand-in needs the authority's written approval.
const longAbsenceDays = 90

// milestones are the days of an absence on which the clinic has to do something outside the system, longest first.
var milestones = []struct {
	days int
	todo string
}{
	{180, "Vắng quá 180 ngày thì phải làm thủ tục đổi người chịu trách nhiệm chuyên môn."},
	{longAbsenceDays, "Phải có văn bản chấp thuận của cơ quan cấp giấy phép hoạt động."},
	{15, "Phòng khám phải thông báo cho cơ quan cấp giấy phép hoạt động."},
}

// absence is a run of days, its first and last included.
type absence struct{ first, last time.Time }

func (a absence) days() int { return int(a.last.Sub(a.first).Hours()/24) + 1 }

func lastDay(endsAt time.Time) time.Time { return care.DateOf(endsAt.Add(-time.Microsecond)) }

// absenceAround is how long the head is away around this day. Delegations that follow each other are one absence, so two
// of 60 days don't get around the 90-day rule.
func absenceAround(delegations []*ent.HeadDelegation, day time.Time) absence {
	var spans []absence
	for _, d := range delegations {
		span := absence{care.DateOf(d.StartsAt), lastDay(d.EndsAt)}
		if d.RevokedAt != nil {
			if !d.RevokedAt.After(d.StartsAt) {
				continue
			}
			if revokedOn := care.DateOf(*d.RevokedAt); revokedOn.Before(span.last) {
				span.last = revokedOn
			}
		}
		spans = append(spans, span)
	}
	slices.SortFunc(spans, func(a, b absence) int { return cmp.Or(a.first.Compare(b.first), a.last.Compare(b.last)) })

	found := absence{day, day}
	var run absence
	for i, span := range spans {
		if i > 0 && !span.first.After(run.last.AddDate(0, 0, 1)) {
			if span.last.After(run.last) {
				run.last = span.last
			}
		} else {
			run = span
		}
		if !run.first.After(day) && !day.After(run.last) {
			found = run
		}
	}
	return found
}

// Remind tells people what a long absence asks of the clinic, and logs the delegations that ran out.
func (f *Feature) Remind(ctx context.Context) error {
	now := f.Now()
	running, err := f.DB.HeadDelegation.Query().
		Where(headdelegation.RevokedAtIsNil(), headdelegation.StartsAtLTE(now), headdelegation.EndsAtGT(now)).All(ctx)
	if err != nil {
		return err
	}
	for _, d := range running {
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.remindOf(ctx, db, d) }); err != nil {
			return err
		}
	}

	ended, err := f.DB.HeadDelegation.Query().
		Where(headdelegation.RevokedAtIsNil(), headdelegation.EndsAtLTE(now), headdelegation.IsEndLoggedEQ(false)).All(ctx)
	if err != nil {
		return err
	}
	for _, d := range ended {
		err := f.InTx(ctx, func(db *ent.Client) error {
			// Skip one that another server logged in the meantime.
			logged, err := db.HeadDelegation.Update().
				Where(headdelegation.IDEQ(d.ID), headdelegation.IsEndLoggedEQ(false)).SetIsEndLogged(true).Save(ctx)
			if err != nil || logged == 0 {
				return err
			}
			return audit.BySystem("head_delegation.expired").On("head_delegation", d.ID).Record(ctx, db)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) remindOf(ctx context.Context, db *ent.Client, d *ent.HeadDelegation) error {
	// Locked, so two servers don't both send the reminder.
	all, err := db.HeadDelegation.Query().
		Where(headdelegation.FromAccountIDEQ(d.FromAccountID), headdelegation.RoleIDEQ(d.RoleID)).
		Order(ent.Asc(headdelegation.FieldID)).ForUpdate().All(ctx)
	if err != nil {
		return err
	}
	away := absenceAround(all, f.Today())
	days := absence{away.first, f.Today()}.days()
	reminded := 0
	for _, other := range all {
		if first := care.DateOf(other.StartsAt); !first.Before(away.first) && !first.After(away.last) {
			reminded = max(reminded, other.RemindedDays)
		}
	}
	for _, milestone := range milestones {
		if days < milestone.days {
			continue
		}
		if reminded >= milestone.days {
			return nil
		}
		if err := db.HeadDelegation.UpdateOneID(d.ID).SetRemindedDays(milestone.days).Exec(ctx); err != nil {
			return err
		}
		managers, err := f.HolderIDs(ctx, db, rbac.HeadDelegationsManage)
		if err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "head_delegation.absence", Title: fmt.Sprintf("Trưởng khoa đã vắng %d ngày", days), Body: milestone.todo,
		}, append(managers, d.FromAccountID, d.ToAccountID)...)
	}
	return nil
}
