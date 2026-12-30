package complaints

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type AcknowledgeInput struct {
	rest.ID
	Body struct {
		ToldVia string `json:"told_via" enum:"app,phone,paper"`
	}
}

type RouteInput struct {
	rest.ID
	Body struct {
		Category    string `json:"category" enum:"clinical,administrative"`
		IsAboutHead bool   `json:"is_about_head"`
		Reason      string `json:"reason" maxLength:"1000"`
	}
}

func (f *Feature) change(
	ctx context.Context, acc *ent.Account, id uuid.UUID,
	step func(db *ent.Client, v viewer, filed *ent.Complaint) error,
) error {
	if err := f.RequirePermission(ctx, acc, staffPermissions...); err != nil {
		return err
	}
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return err
	}
	var filed *ent.Complaint
	err = f.InTx(ctx, func(db *ent.Client) error {
		if _, err := db.Complaint.Query().Where(complaint.IDEQ(id)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		var err error
		if filed, err = load(ctx, db, complaint.IDEQ(id)); err != nil {
			return err
		}
		return step(db, v, filed)
	})
	if errors.Is(err, rbac.ErrForbidden) {
		return f.refuse(ctx, acc, filed)
	}
	return err
}

func (v viewer) refusalFor(filed *ent.Complaint) error {
	isDisqualified := filed.IsAboutHead && v.mayAnswerHead && v.mayAnswerClinical
	if isDisqualified && !v.isSender(filed) && !v.isSubject(filed) {
		return rest.Refuse("needs_second_approver", "Khiếu nại về Trưởng khoa phải do người duyệt thứ hai trả lời.")
	}
	return rbac.ErrForbidden
}

func (f *Feature) isLetterNeeded(ctx context.Context, db *ent.Client, filed *ent.Complaint) (bool, error) {
	if !filed.IsAboutHead {
		return false, nil
	}
	approvers, err := f.secondApprovers(ctx, db)
	return needsLetter(filed, approvers), err
}

func checkToldVia(ctx context.Context, db *ent.Client, filed *ent.Complaint, toldVia string) error {
	if toldVia != "app" {
		return nil
	}
	isActive, err := care.IsActive(ctx, db, care.Or0(filed.SenderAccountID))
	if err != nil || isActive {
		return err
	}
	return rest.Invalid("told_via", "Người gửi không dùng ứng dụng. Hãy báo qua điện thoại hoặc bằng văn bản.")
}

func (f *Feature) acknowledgeWith(update *ent.ComplaintUpdateOne, filed *ent.Complaint, accountID int64, toldVia string) {
	if filed.Status != complaint.StatusReceived {
		return
	}
	update.SetStatus(complaint.StatusAcknowledged).SetAcknowledgedAt(f.Now()).SetAcknowledgedBy(accountID).
		SetAcknowledgedVia(complaint.AcknowledgedVia(toldVia))
}

func (f *Feature) acknowledge(ctx context.Context, acc *ent.Account, in *AcknowledgeInput) (*struct{}, error) {
	return nil, f.change(ctx, acc, in.ID.ID, func(db *ent.Client, v viewer, filed *ent.Complaint) error {
		isLetterNeeded, err := f.isLetterNeeded(ctx, db, filed)
		if err != nil {
			return err
		}
		if !v.mayAcknowledge(filed, isLetterNeeded) {
			return v.refusalFor(filed)
		}
		if filed.Status != complaint.StatusReceived {
			return nil
		}
		if err := checkToldVia(ctx, db, filed, in.Body.ToldVia); err != nil {
			return err
		}
		update := db.Complaint.UpdateOne(filed)
		f.acknowledgeWith(update, filed, acc.ID, in.Body.ToldVia)
		if err := update.Exec(ctx); err != nil {
			return err
		}
		return f.record(ctx, db, audit.By(acc.ID, "complaint.acknowledged"), filed)
	})
}

func (f *Feature) route(ctx context.Context, acc *ent.Account, in *RouteInput) (*struct{}, error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" {
		return nil, errNoReason()
	}
	category := complaint.Category(in.Body.Category)
	return nil, f.change(ctx, acc, in.ID.ID, func(db *ent.Client, v viewer, filed *ent.Complaint) error {
		isThere := filed.Category == category && filed.IsAboutHead == in.Body.IsAboutHead
		if isThere && care.Or0(filed.ReroutedBy) == acc.ID {
			return nil
		}
		if !v.isResponder(filed) {
			return v.refusalFor(filed)
		}
		if isThere {
			return nil
		}
		if filed.Status == complaint.StatusAnswered {
			return errAnswered()
		}
		err := db.Complaint.UpdateOne(filed).SetCategory(category).SetIsAboutHead(in.Body.IsAboutHead).
			SetRerouteReason(reason).SetIsRerouteReasonShared(true).SetReroutedBy(acc.ID).SetReroutedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.record(ctx, db, audit.By(acc.ID, "complaint.rerouted").Changed("routing"), filed); err != nil {
			return err
		}
		filed.Category, filed.IsAboutHead = category, in.Body.IsAboutHead
		return f.tellStaff(ctx, db, filed, care.Notice{
			Type: "complaint.assigned", Title: "Có khiếu nại được chuyển đến", Body: "Mở ứng dụng để xem hạn và xử lý.",
		}, rbac.ComplaintsManage)
	})
}

func errNoReason() error { return rest.Invalid("reason", "Hãy nhập lý do.") }

func errAnswered() error {
	return rest.Refuse("already_answered", "Khiếu nại này đã được trả lời.")
}
