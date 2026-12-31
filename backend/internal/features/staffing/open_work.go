package staffing

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/alert"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// OpenWork is what still has to be handed over, by id. It names no patient: whoever manages accounts may not be allowed
// to know who is treated.
type OpenWork struct {
	Patients  []uuid.UUID `json:"episodes" doc:"Treatments they are the main doctor or therapist of"`
	Visits    []uuid.UUID `json:"visits" doc:"Booked visits still to come"`
	Sessions  []uuid.UUID `json:"therapy_sessions" doc:"Booked sessions still to come"`
	Proposals []uuid.UUID `json:"proposals" doc:"Proposals waiting for a decision, made by or to them"`
	Alerts    []uuid.UUID `json:"alerts" doc:"Open alerts of their patients"`
}

func (w OpenWork) count() int {
	return len(w.Patients) + len(w.Visits) + len(w.Sessions) + len(w.Proposals) + len(w.Alerts)
}

func (f *Feature) openWorkOf(ctx context.Context, db *ent.Client, accountID int64) (OpenWork, error) {
	var work OpenWork
	held, err := db.Assignment.Query().Where(
		assignment.EndedAtIsNil(), assignment.Or(assignment.DoctorIDEQ(accountID), assignment.TherapistIDEQ(accountID)),
	).All(ctx)
	if err != nil {
		return work, err
	}
	work.Patients = []uuid.UUID{}
	var asDoctor []uuid.UUID
	for _, a := range held {
		work.Patients = append(work.Patients, a.EpisodeID)
		if a.DoctorID != nil {
			asDoctor = append(asDoctor, a.EpisodeID)
		}
	}
	work.Visits, err = db.Visit.Query().Where(
		visit.StatusEQ(visit.StatusBooked), visit.Or(visit.StartsAtIsNil(), visit.StartsAtGT(f.Now())),
		visit.Or(visit.DoctorIDEQ(accountID), visit.CoveringDoctorIDEQ(accountID)),
	).IDs(ctx)
	if err != nil {
		return work, err
	}
	work.Sessions, err = db.TherapySession.Query().Where(
		therapysession.StatusEQ(therapysession.StatusBooked), therapysession.StartsAtGT(f.Now()),
		therapysession.Or(therapysession.TherapistIDEQ(accountID), therapysession.CoveringTherapistIDEQ(accountID)),
	).IDs(ctx)
	if err != nil {
		return work, err
	}
	work.Proposals, err = db.Proposal.Query().Where(
		proposal.StatusEQ(proposal.StatusPending), proposal.Or(proposal.DoctorIDEQ(accountID), proposal.TherapistIDEQ(accountID)),
	).IDs(ctx)
	if err != nil {
		return work, err
	}
	work.Alerts, err = db.Alert.Query().Where(
		alert.ClosedAtIsNil(), alert.HasEpisodeWith(treatmentepisode.IDIn(asDoctor...)),
	).IDs(ctx)
	return work, err
}

func (f *Feature) showOpenWork(ctx context.Context, acc *ent.Account, in *AccountID) (*rest.Body[OpenWork], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	if _, err := f.DB.Account.Get(ctx, in.Account); err != nil {
		return nil, err
	}
	work, err := f.openWorkOf(ctx, f.DB, in.Account)
	if err != nil {
		return nil, err
	}
	return rest.OK(work)
}
