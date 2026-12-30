package treatment

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ClinicConsentInput struct {
	rest.ID
	Body struct {
		Decision          string     `json:"decision" enum:"agreed,refused,withdrawn"`
		Reason            string     `json:"reason" minLength:"1" maxLength:"1000" pattern:"\\S"`
		AdvanceWishFileID *uuid.UUID `json:"advance_wish_file_id,omitempty" doc:"A copy of the treatment wishes the patient put in writing before"`
	}
}

type ClinicRefusalDTO struct {
	Decision  string    `json:"decision" enum:"refused,withdrawn"`
	DecidedAt time.Time `json:"decided_at"`
	Reason    string    `json:"reason,omitempty" doc:"Only for the main doctor and those who see every roadmap"`
}

func (f *Feature) clinicRefusal(
	ctx context.Context, actor care.Actor, version *ent.RoadmapVersion, consent *ent.TreatmentConsent,
) (*ClinicRefusalDTO, error) {
	if isAgreed(consent) || care.IsOpenForClinic(consent, version) {
		return nil, nil
	}
	refusal := &ClinicRefusalDTO{Decision: string(consent.Decision), DecidedAt: consent.DecidedAt}
	mayReadReason := seesDrafts(actor)
	if !mayReadReason && !actor.IsPatientSide() {
		var err error
		if mayReadReason, err = f.Holds(ctx, actor.Account, rbac.RoadmapsViewAll); err != nil {
			return nil, err
		}
	}
	if mayReadReason {
		refusal.Reason = care.Or0(consent.Reason)
	}
	return refusal, nil
}

func (f *Feature) decideForClinic(ctx context.Context, acc *ent.Account, in *ClinicConsentInput) (*rest.Body[consentBody], error) {
	actor, cs, _, err := f.openVersion(ctx, acc, in.ID.ID,
		care.Party{Relation: care.Staff, Permission: rbac.TreatmentConsentsDecide})
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = f.InTx(ctx, func(db *ent.Client) error {
		id, err = f.storeClinicConsent(ctx, db, actor, cs, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return f.showConsent(ctx, id)
}

func (f *Feature) storeClinicConsent(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ClinicConsentInput,
) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	version, err := db.RoadmapVersion.Get(ctx, in.ID.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := requireApproved(version); err != nil {
		return uuid.Nil, err
	}
	if err := cs.LockPatient(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := f.requireClinicDecides(ctx, db, cs.Patient.ID); err != nil {
		return uuid.Nil, err
	}

	reason := strings.TrimSpace(in.Body.Reason)
	latest, err := care.LatestConsent(ctx, db, version)
	if err != nil {
		return uuid.Nil, err
	}
	if isSameDecision(latest, actor.Account.ID, in, reason) {
		return latest.ID, nil
	}
	if err := f.checkAdvanceWish(ctx, db, actor.Account.ID, in.Body.AdvanceWishFileID); err != nil {
		return uuid.Nil, err
	}

	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if doctor == 0 {
		return uuid.Nil, rest.Refuse("wrong_state", "Đợt điều trị này chưa có bác sĩ chính.")
	}
	consent, err := db.TreatmentConsent.Create().SetEpisodeID(cs.Episode.ID).SetRoadmapVersionID(version.ID).
		SetExplainedBy(doctor).SetDeciderKind(treatmentconsent.DeciderKindClinic).
		SetDeciderAccountID(actor.Account.ID).SetDeciderName(care.AccountName(actor.Account)).
		SetDecision(treatmentconsent.Decision(in.Body.Decision)).SetMethod(treatmentconsent.MethodInApp).
		SetReason(reason).SetNillableEvidenceFileID(in.Body.AdvanceWishFileID).SetDecidedAt(f.Now()).Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return consent.ID, f.logAndAnnounceConsent(ctx, db, actor, cs, consent)
}

func (f *Feature) requireClinicDecides(ctx context.Context, db *ent.Client, patientID uuid.UUID) error {
	maker, err := f.DecisionMakers.For(ctx, db, patientID)
	if err != nil {
		return err
	}
	switch maker.Kind {
	case care.ClinicDecides:
		return nil
	case care.NobodyDecidesYet:
		return refuseUnassessed()
	default:
		return rest.Refuse("not_needed", "Người bệnh đã có người quyết định.")
	}
}

func (f *Feature) checkAdvanceWish(ctx context.Context, db *ent.Client, accountID int64, fileID *uuid.UUID) error {
	if fileID == nil {
		return nil
	}
	isUsable, err := f.Files.IsUsable(ctx, db, *fileID, "advance_wish", accountID)
	if err == nil && !isUsable {
		err = rest.Invalid("advance_wish_file_id", "Hãy đính kèm lại bản chụp nguyện vọng.")
	}
	return err
}

func isSameDecision(latest *ent.TreatmentConsent, deciderID int64, in *ClinicConsentInput, reason string) bool {
	isAboutThisVersion := latest != nil && latest.RoadmapVersionID == in.ID.ID
	return isAboutThisVersion && care.Or0(latest.DeciderAccountID) == deciderID &&
		string(latest.Decision) == in.Body.Decision && care.Or0(latest.Reason) == reason && care.Or0(latest.EvidenceFileID) == care.Or0(in.Body.AdvanceWishFileID)
}

func (f *Feature) isWaitingForClinic(
	ctx context.Context, db *ent.Client, version *ent.RoadmapVersion, patientID uuid.UUID,
) (bool, error) {
	consent, err := care.LatestConsent(ctx, db, version)
	if err != nil {
		return false, err
	}
	if !care.IsOpenForClinic(consent, version) {
		return false, nil
	}
	maker, err := f.DecisionMakers.For(ctx, db, patientID)
	return maker.Kind == care.ClinicDecides, err
}

type WaitingClinicConsentDTO struct {
	RoadmapVersionID uuid.UUID       `json:"roadmap_version_id"`
	VersionNo        int             `json:"version_no"`
	Name             *string         `json:"name,omitempty"`
	ApprovedAt       time.Time       `json:"approved_at"`
	Patient          care.PatientRef `json:"patient"`
}

type waitingClinicConsentsBody struct {
	Waiting []WaitingClinicConsentDTO `json:"waiting_clinic_consents" doc:"Oldest first"`
}

func (f *Feature) waitingClinicConsents(
	ctx context.Context, acc *ent.Account, _ *struct{},
) (*rest.Body[waitingClinicConsentsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.TreatmentConsentsDecide); err != nil {
		return nil, err
	}
	if err := f.LogListView(ctx, acc, "waiting_clinic_consents"); err != nil {
		return nil, err
	}
	versions, err := f.DB.RoadmapVersion.Query().Where(
		roadmapversion.StatusEQ(roadmapversion.StatusApproved),
		roadmapversion.HasEpisodeWith(
			treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted),
			treatmentepisode.HasPatientWith(care.NotOwn(acc.ID)),
		),
	).Order(ent.Asc(roadmapversion.FieldApprovedAt, roadmapversion.FieldID)).
		WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() }).All(ctx)
	if err != nil {
		return nil, err
	}

	waiting := []WaitingClinicConsentDTO{}
	for _, version := range versions {
		person := version.Edges.Episode.Edges.Patient
		isWaiting, err := f.isWaitingForClinic(ctx, f.DB, version, person.ID)
		if err != nil {
			return nil, err
		}
		if !isWaiting {
			continue
		}
		waiting = append(waiting, WaitingClinicConsentDTO{
			RoadmapVersionID: version.ID, VersionNo: version.VersionNo, Name: version.Name, ApprovedAt: *version.ApprovedAt,
			Patient: care.ToPatientRef(person),
		})
	}
	return rest.OK(waitingClinicConsentsBody{waiting})
}
