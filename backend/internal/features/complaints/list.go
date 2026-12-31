package complaints

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type ListMineInput struct {
	rest.Page
}

type ListInput struct {
	rest.Page
	Status    string `query:"status" enum:"received,acknowledged,answered"`
	IsOverdue bool   `query:"is_overdue" doc:"Only those with a deadline behind them"`
}

func (f *Feature) listMine(ctx context.Context, acc *ent.Account, in *ListMineInput) (*rest.Body[complaintsBody], error) {
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	mine, err := f.page(ctx, v, in.Page, complaint.SenderAccountIDEQ(acc.ID))
	if err != nil {
		return nil, err
	}
	mine.Body.KnownPhone, err = f.recordedPhone(ctx, &acc.ID)
	return mine, err
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[complaintsBody], error) {
	if err := f.RequirePermission(ctx, acc, staffPermissions...); err != nil {
		return nil, err
	}
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	filters := []predicate.Complaint{v.visible()}
	if in.Status != "" {
		filters = append(filters, complaint.StatusEQ(complaint.Status(in.Status)))
	}
	if in.IsOverdue {
		filters = append(filters, f.overdue())
	}
	if err := f.LogListView(ctx, acc, "complaints"); err != nil {
		return nil, err
	}
	return f.page(ctx, v, in.Page, filters...)
}

func (f *Feature) overdue() predicate.Complaint {
	today := f.Today()
	return complaint.And(
		complaint.StatusNEQ(complaint.StatusAnswered),
		complaint.Or(
			complaint.And(complaint.StatusEQ(complaint.StatusReceived), complaint.AckDueOnLT(today)),
			complaint.And(complaint.ExtendedDueOnIsNil(), complaint.AnswerDueOnLT(today)),
			complaint.ExtendedDueOnLT(today),
		),
	)
}

func (f *Feature) page(
	ctx context.Context, v viewer, asked rest.Page, filters ...predicate.Complaint,
) (*rest.Body[complaintsBody], error) {
	query := f.DB.Complaint.Query().Where(filters...).WithPatient(namedPatient).
		Order(ent.Desc(complaint.FieldID)).Limit(asked.Limit + 1)
	if cursor, ok := asked.After(); ok {
		query.Where(complaint.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(asked, rows, func(filed *ent.Complaint) uuid.UUID { return filed.ID })
	out, err := f.toDTOs(ctx, v, rows)
	if err != nil {
		return nil, err
	}
	answerWorkingDays, isSet, err := settings.NumberIfSet(ctx, f.DB, answerWorkingDaysSetting)
	if err != nil {
		return nil, err
	}
	calendar, err := f.calendarKind(ctx)
	if err != nil {
		return nil, err
	}
	body := complaintsBody{Complaints: out, NextCursor: next, Calendar: calendar}
	if isSet {
		body.AnswerWorkingDays = &answerWorkingDays
	}
	return rest.OK(body)
}

func (f *Feature) show(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[complaintBody], error) {
	if err := f.RequirePermission(ctx, acc, staffPermissions...); err != nil {
		return nil, err
	}
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	filed, err := load(ctx, f.DB, complaint.IDEQ(in.ID))
	if err != nil {
		return nil, err
	}
	seen := v.viewOf(filed)
	if seen == viewNone {
		return nil, f.refuse(ctx, acc, filed)
	}
	if seen == viewFull && !v.isSender(filed) {
		entry := audit.By(acc.ID, "record.viewed")
		role := "staff"
		if v.isSuperAdmin {
			role = "super_admin"
		}
		entry.ActorRole = &role
		if err := f.record(ctx, f.DB, entry, filed); err != nil {
			return nil, err
		}
	}
	out, err := f.toDTOs(ctx, v, []*ent.Complaint{filed})
	if err != nil {
		return nil, err
	}
	if details := out[0].Details; details != nil && !v.isSender(filed) {
		if err := f.describeForHandler(ctx, acc, filed, details); err != nil {
			return nil, err
		}
	}
	return rest.OK(complaintBody{out[0]})
}

func (f *Feature) present(ctx context.Context, acc *ent.Account, id uuid.UUID) (*rest.Body[complaintBody], error) {
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	filed, err := load(ctx, f.DB, complaint.IDEQ(id))
	if err != nil {
		return nil, err
	}
	out, err := f.toDTOs(ctx, v, []*ent.Complaint{filed})
	if err != nil {
		return nil, err
	}
	return rest.OK(complaintBody{out[0]})
}

func (f *Feature) toDTOs(ctx context.Context, v viewer, rows []*ent.Complaint) ([]ComplaintDTO, error) {
	var approvers []int64
	for _, filed := range rows {
		if filed.IsAboutHead {
			var err error
			if approvers, err = f.secondApprovers(ctx, f.DB); err != nil {
				return nil, err
			}
			break
		}
	}
	var senderIDs, handlerIDs []int64
	for _, filed := range rows {
		senderIDs = append(senderIDs, care.Or0(filed.SenderAccountID))
		handlerIDs = append(handlerIDs,
			care.Or0(filed.AcknowledgedBy), care.Or0(filed.ReroutedBy), care.Or0(filed.AnsweredBy))
	}
	handlers, err := care.LoadPeople(ctx, f.DB, handlerIDs, nil)
	if err != nil {
		return nil, err
	}
	activeSenders, err := activeAccounts(ctx, f.DB, senderIDs)
	if err != nil {
		return nil, err
	}

	titles := f.Titles()
	out := make([]ComplaintDTO, len(rows))
	for i, filed := range rows {
		isLetterNeeded := needsLetter(filed, approvers)
		out[i] = f.toDTO(v, filed, isLetterNeeded)
		if details := out[i].Details; details != nil {
			details.CanTellInApp = activeSenders[care.Or0(filed.SenderAccountID)]
			details.AcknowledgedBy = handlers.Name(filed.AcknowledgedBy)
			details.ReroutedBy = handlers.Name(filed.ReroutedBy)
			details.AnsweredBy = handlers.Name(filed.AnsweredBy)
			if err := titleActors(ctx, titles, filed, details); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (f *Feature) toDTO(v viewer, filed *ent.Complaint, isLetterNeeded bool) ComplaintDTO {
	dto := ComplaintDTO{
		ID:            filed.ID,
		Channel:       string(filed.Channel),
		Category:      string(filed.Category),
		ReceivedOn:    *care.Day(&filed.ReceivedOn),
		AckDueOn:      *care.Day(&filed.AckDueOn),
		AnswerDueOn:   *care.Day(&filed.AnswerDueOn),
		ExtendedDueOn: care.Day(filed.ExtendedDueOn),
		Status:        string(filed.Status),
		IsOverdue:     f.isOverdue(filed),
		Actions:       v.actionsOn(filed, isLetterNeeded),
	}
	isOpen := filed.Status != complaint.StatusAnswered
	dto.NeedsPaperAnswer = isOpen && isLetterNeeded && v.recordsLetters(filed)
	if v.viewOf(filed) != viewFull {
		return dto
	}
	details := &ComplaintDetailsDTO{
		IsAboutHead:      filed.IsAboutHead,
		SenderName:       filed.SenderName,
		SenderPhone:      filed.SenderPhone,
		Content:          filed.Content,
		AcknowledgedAt:   filed.AcknowledgedAt,
		AcknowledgedVia:  text(filed.AcknowledgedVia),
		ExtensionReason:  filed.ExtensionReason,
		ExtensionToldVia: text(filed.ExtensionToldVia),
		Answer:           filed.Answer,
		AnsweredAt:       filed.AnsweredAt,
		AnsweredVia:      text(filed.AnsweredVia),
		ExtendedAt:       filed.ExtendedAt,
		ReroutedAt:       filed.ReroutedAt,
		AnsweringRole:    answeringRole(filed, isLetterNeeded),
		SentAt:           filed.CreatedAt,
		WantedVia:        text(filed.WantedVia),
		WantedContact:    filed.WantedContact,
		OtherViaReason:   filed.OtherViaReason,
	}
	if filed.Edges.Patient != nil {
		about := care.ToPatientRef(filed.Edges.Patient)
		details.Patient = &about
	}
	if !v.isSender(filed) || filed.IsRerouteReasonShared {
		details.RerouteReason = filed.RerouteReason
	}
	dto.Details = details
	return dto
}
