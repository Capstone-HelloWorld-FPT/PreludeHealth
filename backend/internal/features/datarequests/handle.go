package datarequests

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type AcknowledgeInput struct {
	rest.ID
	Body struct {
		Plan              string `json:"plan,omitempty" maxLength:"2000" doc:"How it will be done. Left out by whoever can't read the request"`
		Handler           string `json:"handler" enum:"reception,main_doctor,admin"`
		NeedsOutsideParty bool   `json:"needs_outside_party" doc:"Gives more days. Once set it stays"`
		ToldVia           string `json:"told_via" enum:"app,phone,paper"`
	}
}

type ReassignInput struct {
	rest.ID
	Body struct {
		About   string `json:"about" enum:"administrative,clinical,account,files"`
		Handler string `json:"handler" enum:"reception,main_doctor,admin"`
		Reason  string `json:"reason" maxLength:"1000"`
	}
}

type step struct {
	db      *ent.Client
	viewer  viewer
	filed   *ent.DataRequest
	doctors mainDoctors
}

func (f *Feature) change(ctx context.Context, acc *ent.Account, id uuid.UUID, work func(step) error) error {
	if err := f.RequirePermission(ctx, acc, staffPermissions...); err != nil {
		return err
	}
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return err
	}
	var filed *ent.DataRequest
	err = f.InTx(ctx, func(db *ent.Client) error {
		if _, err := db.DataRequest.Query().Where(datarequest.IDEQ(id)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		var err error
		if filed, err = load(ctx, db, datarequest.IDEQ(id)); err != nil {
			return err
		}
		doctors, err := f.mainDoctorsOf(ctx, db, filed)
		if err != nil {
			return err
		}
		return work(step{db, v, filed, doctors})
	})
	if errors.Is(err, rbac.ErrForbidden) {
		return f.refuse(ctx, acc, filed)
	}
	return err
}

func checkHandler(about datarequest.About, handler datarequest.Handler) error {
	isClinical := about == datarequest.AboutClinical
	if isClinical != (handler == datarequest.HandlerMainDoctor) {
		return rest.Invalid("handler", "Phần chuyên môn do bác sĩ xử lý, phần khác do lễ tân hoặc Quản trị xử lý.")
	}
	return nil
}

func checkToldVia(ctx context.Context, db *ent.Client, filed *ent.DataRequest, toldVia string) error {
	if toldVia != "app" {
		return nil
	}
	isActive, err := care.IsActive(ctx, db, care.Or0(filed.RequesterAccountID))
	if err != nil || isActive {
		return err
	}
	return rest.Invalid("told_via", "Người yêu cầu không dùng ứng dụng. Hãy báo qua điện thoại hoặc bằng văn bản.")
}

func planOf(s step, written string) (string, error) {
	if s.viewer.viewOf(s.filed, s.doctors) == viewFull {
		if written == "" {
			return "", rest.Invalid("plan", "Hãy ghi cách phòng khám sẽ làm.")
		}
		return written, nil
	}
	if written != "" {
		return "", rest.Invalid("plan", "Bạn không đọc được nội dung yêu cầu nên chỉ gửi được câu mẫu.")
	}
	if s.filed.Plan != nil {
		return *s.filed.Plan, nil
	}
	if len(s.doctors[care.Or0(s.filed.PatientID)]) == 0 {
		return "Trưởng khoa sẽ xử lý trong hạn.", nil
	}
	return "Bác sĩ chính sẽ xử lý trong hạn.", nil
}

func (f *Feature) acknowledge(ctx context.Context, acc *ent.Account, in *AcknowledgeInput) (*struct{}, error) {
	written := strings.TrimSpace(in.Body.Plan)
	handler := datarequest.Handler(in.Body.Handler)
	return nil, f.change(ctx, acc, in.ID.ID, func(s step) error {
		filed := s.filed
		isAcknowledged := filed.Status != datarequest.StatusReceived
		isSaid := written == "" || care.Or0(filed.Plan) == written
		isSame := isAcknowledged && isSaid && filed.Handler == handler &&
			(filed.NeedsOutsideParty || !in.Body.NeedsOutsideParty)
		isMine := care.Or0(filed.AcknowledgedBy) == acc.ID || care.Or0(filed.HandlerChangedBy) == acc.ID
		isOwnRepeat := isSame && isMine
		if isOwnRepeat {
			return nil
		}
		if !s.viewer.mayAcknowledge(filed, s.doctors) {
			return rbac.ErrForbidden
		}
		if isSame {
			return nil
		}
		if filed.Status == datarequest.StatusAnswered {
			return errAnswered()
		}
		plan, err := planOf(s, written)
		if err != nil {
			return err
		}
		if err := checkHandler(filed.About, handler); err != nil {
			return err
		}
		if err := checkToldVia(ctx, s.db, filed, in.Body.ToldVia); err != nil {
			return err
		}

		update := s.db.DataRequest.UpdateOne(filed).SetPlan(plan)
		changed := []string{"plan"}
		if !isAcknowledged {
			update.SetStatus(datarequest.StatusInProgress).SetAcknowledgedAt(f.Now()).SetAcknowledgedBy(acc.ID).
				SetAcknowledgedVia(datarequest.AcknowledgedVia(in.Body.ToldVia))
		}
		if in.Body.NeedsOutsideParty && !filed.NeedsOutsideParty {
			if err := f.giveMoreDays(ctx, s, update); err != nil {
				return err
			}
			changed = append(changed, "needs_outside_party", "due_on")
		}
		isPassedOn := filed.Handler != handler
		if isPassedOn {
			update.SetHandler(handler).SetHandlerChangedBy(acc.ID).SetHandlerChangedAt(f.Now()).
				ClearHandlerReason().SetIsHandlerReasonShared(false)
			changed = append(changed, "handler")
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		entry := audit.By(acc.ID, "data_request.acknowledged").Changed(changed...)
		if err := f.record(ctx, s.db, entry, filed); err != nil {
			return err
		}
		if isPassedOn {
			filed.Handler = handler
			if err := f.tellStaff(ctx, s.db, filed, newsOfPassingOn); err != nil {
				return err
			}
		}
		return f.Tell(ctx, s.db, care.Notice{
			Type: "data_request.acknowledged", Title: "Phòng khám đã báo cách xử lý yêu cầu về dữ liệu của bạn",
			Body: "Mở ứng dụng để xem phòng khám sẽ làm gì và hạn làm xong.",
		}, care.Or0(filed.RequesterAccountID))
	})
}

var newsOfPassingOn = care.Notice{
	Type: "data_request.assigned", Title: "Có yêu cầu về dữ liệu được chuyển đến",
	Body: "Mở ứng dụng để xem hạn và xử lý.",
}

func (f *Feature) giveMoreDays(ctx context.Context, s step, update *ent.DataRequestUpdateOne) error {
	if s.filed.ExtendedDueOn != nil {
		return rest.Invalid("needs_outside_party", "Yêu cầu đã được dời hạn nên không đổi hạn luật được nữa.")
	}
	if f.IsOverdue(s.filed.DueOn) {
		return rest.Refuse("overdue", "Đã quá hạn nên không lùi được hạn. Hãy trả lời ngay.")
	}
	dueOn, err := answerDueOn(ctx, f.Clinic, s.db, s.filed.Kind, s.filed.ReceivedOn, true)
	if err != nil {
		return err
	}
	update.SetNeedsOutsideParty(true).SetDueOn(dueOn).SetAnswerRemindersSent(0)
	return nil
}

func (f *Feature) reassign(ctx context.Context, acc *ent.Account, in *ReassignInput) (*struct{}, error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" {
		return nil, rest.Invalid("reason", "Hãy nhập lý do.")
	}
	about, handler := datarequest.About(in.Body.About), datarequest.Handler(in.Body.Handler)
	return nil, f.change(ctx, acc, in.ID.ID, func(s step) error {
		filed := s.filed
		isThere := filed.About == about && filed.Handler == handler
		if isThere && care.Or0(filed.HandlerChangedBy) == acc.ID {
			return nil
		}
		if !s.viewer.mayReassign(filed, s.doctors) {
			return rbac.ErrForbidden
		}
		if isThere {
			return nil
		}
		if filed.Status == datarequest.StatusAnswered {
			return errAnswered()
		}
		if !fits(filed.Subject, about) {
			return errWrongPart()
		}
		if err := checkHandler(about, handler); err != nil {
			return err
		}
		err := s.db.DataRequest.UpdateOne(filed).SetAbout(about).SetHandler(handler).SetHandlerReason(reason).
			SetIsHandlerReasonShared(true).SetHandlerChangedBy(acc.ID).SetHandlerChangedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		entry := audit.By(acc.ID, "data_request.reassigned").Changed("about", "handler")
		if err := f.record(ctx, s.db, entry, filed); err != nil {
			return err
		}
		filed.About, filed.Handler = about, handler
		return f.tellStaff(ctx, s.db, filed, newsOfPassingOn)
	})
}

func errAnswered() error {
	return rest.Refuse("already_answered", "Yêu cầu này đã được trả lời.")
}
