package datarequests

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

func (f *Feature) present(ctx context.Context, acc *ent.Account, id uuid.UUID) (*rest.Body[dataRequestBody], error) {
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	filed, err := load(ctx, f.DB, datarequest.IDEQ(id))
	if err != nil {
		return nil, err
	}
	return f.respond(ctx, v, filed)
}

func (f *Feature) respond(ctx context.Context, v viewer, filed *ent.DataRequest) (*rest.Body[dataRequestBody], error) {
	out, err := f.toDTOs(ctx, v, []*ent.DataRequest{filed})
	if err != nil {
		return nil, err
	}
	return rest.OK(dataRequestBody{out[0]})
}

func (f *Feature) toDTOs(ctx context.Context, v viewer, rows []*ent.DataRequest) ([]DataRequestDTO, error) {
	doctors, err := f.mainDoctorsOf(ctx, f.DB, rows...)
	if err != nil {
		return nil, err
	}
	var requesterIDs []int64
	for _, filed := range rows {
		requesterIDs = append(requesterIDs, care.Or0(filed.RequesterAccountID))
	}
	activeIDs, err := f.DB.Account.Query().
		Where(account.IDIn(requesterIDs...), account.StatusEQ(account.StatusActive)).IDs(ctx)
	if err != nil {
		return nil, err
	}
	canSignIn := make(map[int64]bool, len(activeIDs))
	for _, id := range activeIDs {
		canSignIn[id] = true
	}

	var handlerIDs []int64
	for _, filed := range rows {
		handlerIDs = append(handlerIDs, care.Or0(filed.AcknowledgedBy), care.Or0(filed.HandlerChangedBy),
			care.Or0(filed.AnsweredBy), care.Or0(mainDoctorOf(filed, doctors)))
	}
	handlers, err := care.LoadPeople(ctx, f.DB, handlerIDs, nil)
	if err != nil {
		return nil, err
	}

	titles := f.Titles()
	out := make([]DataRequestDTO, len(rows))
	for i, filed := range rows {
		out[i] = f.toDTO(v, filed, doctors)
		if details := out[i].Details; details != nil {
			details.CanTellInApp = canSignIn[care.Or0(filed.RequesterAccountID)] && !hasRepresentativeLeft(filed)
			details.AcknowledgedBy = handlers.Name(filed.AcknowledgedBy)
			details.HandlerChangedBy = handlers.Name(filed.HandlerChangedBy)
			details.AnsweredBy = handlers.Name(filed.AnsweredBy)
			details.MainDoctor = handlers.Name(mainDoctorOf(filed, doctors))
			if err := titleActors(ctx, titles, filed, details); err != nil {
				return nil, err
			}
			if err := f.describeErasure(ctx, v, filed, doctors, details); err != nil {
				return nil, err
			}
		}
		if slices.Contains(out[i].Actions, "extend") {
			latest, err := latestExtensionOn(ctx, f.Clinic, f.DB, filed.Kind, filed.DueOn)
			if err != nil {
				return nil, err
			}
			out[i].ExtendableUntil = care.Day(&latest)
		}
	}
	return out, nil
}

func (f *Feature) toDTO(v viewer, filed *ent.DataRequest, doctors mainDoctors) DataRequestDTO {
	dto := DataRequestDTO{
		ID:                filed.ID,
		Channel:           string(filed.Channel),
		Subject:           string(filed.Subject),
		Kind:              string(filed.Kind),
		About:             string(filed.About),
		ReceivedOn:        *care.Day(&filed.ReceivedOn),
		AckDueOn:          *care.Day(&filed.AckDueOn),
		DueOn:             *care.Day(&filed.DueOn),
		NeedsOutsideParty: filed.NeedsOutsideParty,
		ExtendedDueOn:     care.Day(filed.ExtendedDueOn),
		Status:            string(filed.Status),
		Handler:           string(filed.Handler),
		IsOverdue:         f.isOverdue(filed),
		Actions:           v.actionsOn(filed, doctors, filed.ExtendedDueOn == nil && !f.IsOverdue(filed.DueOn)),
	}
	if v.viewOf(filed, doctors) != viewFull {
		return dto
	}
	details := &DataRequestDetailsDTO{
		RequesterKind:    string(filed.RequesterKind),
		RequesterName:    filed.RequesterName,
		Content:          filed.Details,
		Plan:             filed.Plan,
		AcknowledgedAt:   filed.AcknowledgedAt,
		AcknowledgedVia:  text(filed.AcknowledgedVia),
		ExtensionReason:  filed.ExtensionReason,
		ExtensionToldVia: text(filed.ExtensionToldVia),
		Outcome:          text(filed.Outcome),
		Answer:           filed.Answer,
		AnsweredAt:       filed.AnsweredAt,
		AnsweredVia:      text(filed.AnsweredVia),
		ExtendedAt:       filed.ExtendedAt,
		HandlerChangedAt: filed.HandlerChangedAt,
		SentAt:           filed.CreatedAt,
		HandlerRole:      handlerRole(filed, doctors),
		Kept:             []KeptPartDTO{},
		Erased:           []string{},
		Erasable:         []string{},
	}
	if filed.Edges.Patient != nil {
		about := care.ToPatientRef(filed.Edges.Patient)
		details.Patient = &about
	}
	if filed.Edges.Account != nil {
		owner := care.ToAccountRef(filed.Edges.Account)
		details.Account = &owner
	}
	if !v.isRequester(filed) || filed.IsHandlerReasonShared {
		details.HandlerReason = filed.HandlerReason
	}
	dto.Details = details
	return dto
}
