package caregivers

import (
	"context"
	"slices"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/caregiverlink"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type SetInput struct {
	rest.ID
	Body struct {
		Groups []string `json:"groups" enum:"schedule,roadmap,progress,record,ask_ai" maxItems:"5" doc:"schedule is always kept"`
		EndsOn string   `json:"ends_on,omitempty" format:"date" doc:"The last day; empty until somebody ends it"`
	}
}

// set approves a waiting relative, or replaces what an approved one sees. It works from their next request.
func (f *Feature) set(ctx context.Context, acc *ent.Account, in *SetInput) (*rest.Body[linkBody], error) {
	person, err := f.controlled(ctx, acc)
	if err != nil {
		return nil, err
	}
	groups := append([]string{string(care.ScheduleGroup)}, in.Body.Groups...)
	slices.Sort(groups)
	groups = slices.Compact(groups)
	err = f.InTx(ctx, func(db *ent.Client) error {
		row, err := db.CaregiverLink.Query().Where(
			caregiverlink.IDEQ(in.ID.ID), caregiverlink.PatientIDEQ(person.ID),
			caregiverlink.StatusIn(caregiverlink.StatusPending, caregiverlink.StatusActive),
		).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		// Sent twice: nothing changes, so nobody is told again.
		endsOn := ""
		if day := care.Day(row.EndsOn); day != nil {
			endsOn = *day
		}
		if row.Status == caregiverlink.StatusActive && slices.Equal(row.Groups, groups) && endsOn == in.Body.EndsOn {
			return nil
		}
		// Taking permissions away never needs the consent: whoever controls the record may always close it.
		isAdding := row.Status == caregiverlink.StatusPending ||
			slices.ContainsFunc(groups, func(group string) bool { return !slices.Contains(row.Groups, group) })
		if isAdding {
			if err := f.requireSharing(ctx, person.ID); err != nil {
				return err
			}
		}
		update := row.Update().SetStatus(caregiverlink.StatusActive).SetGroups(groups).SetDecidedBy(acc.ID).SetDecidedAt(f.Now())
		if in.Body.EndsOn == "" {
			update.ClearEndsOn()
		} else {
			day := care.ParseDay(in.Body.EndsOn)
			if day.Before(f.Today()) {
				return rest.Invalid("ends_on", "Ngày kết thúc không được ở trong quá khứ.")
			}
			update.SetEndsOn(day)
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		if err := f.record(ctx, db, acc, "caregiver.permissions_changed", row, map[string]any{"groups": groups}); err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "caregiver.permissions_changed", Title: "Quyền xem của bạn đã thay đổi", Body: "Mở ứng dụng để xem.",
		}, *row.CaregiverID)
	})
	if err != nil {
		return nil, err
	}
	row, err := f.DB.CaregiverLink.Query().Where(caregiverlink.IDEQ(in.ID.ID)).WithCaregiver().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(linkBody{toDTO(row)})
}

// end is for whoever controls the record, and for the relative who leaves.
func (f *Feature) end(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	row, err := f.DB.CaregiverLink.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	reason := caregiverlink.EndReasonLeft
	if care.Or0(row.CaregiverID) != acc.ID {
		person, err := f.controlled(ctx, acc)
		if err != nil {
			return nil, err
		}
		if person.ID != row.PatientID {
			return nil, f.Refuse(ctx, acc, person, "caregiver_link", row.ID)
		}
		reason = caregiverlink.EndReasonRevoked
		if row.Status == caregiverlink.StatusPending {
			reason = caregiverlink.EndReasonRejected
		}
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		changed, err := db.CaregiverLink.Update().
			Where(caregiverlink.IDEQ(row.ID), caregiverlink.StatusNEQ(caregiverlink.StatusEnded)).
			SetStatus(caregiverlink.StatusEnded).SetEndReason(reason).SetEndedAt(f.Now()).Save(ctx)
		if err != nil || changed == 0 {
			return err
		}
		if err := f.record(ctx, db, acc, "caregiver.ended", row, map[string]any{"reason": string(reason)}); err != nil {
			return err
		}
		other := row.CreatedBy
		if reason != caregiverlink.EndReasonLeft {
			other = care.Or0(row.CaregiverID)
		}
		return f.Tell(ctx, db, care.Notice{Type: "caregiver.ended", Title: "Một liên kết người nhà đã kết thúc", Body: "Mở ứng dụng để xem."}, other)
	})
}
