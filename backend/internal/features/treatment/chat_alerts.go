package treatment

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/alert"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

const callEmergencyNumber = "call_113"

const (
	alertSent          = "sent"
	alertNotNeeded     = "not_needed"
	alertChoosePatient = "choose_patient"
	alertNoEpisode     = "no_episode"
)

type EmergencySignInput struct {
	Body struct {
		ClientKey uuid.UUID  `json:"client_key"`
		Symptoms  []string   `json:"symptoms" minItems:"1" maxItems:"8" enum:"face_droop,weakness,speech,chest_or_breath,faint_or_seizure,choking,fracture,confusion"`
		PatientID *uuid.UUID `json:"patient_id,omitempty" doc:"Whom a relative of several patients is talking about"`
		As        string     `json:"as,omitempty" enum:"work,personal"`
	}
}

type ChoicePatientDTO struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
}

type EmergencySignDTO struct {
	Guidance string             `json:"guidance" enum:"call_113"`
	Alert    string             `json:"alert" enum:"sent,not_needed,choose_patient,no_episode"`
	Patients []ChoicePatientDTO `json:"patients"`
}

func (f *Feature) reportEmergencySign(
	ctx context.Context, acc *ent.Account, in *EmergencySignInput,
) (*rest.Body[EmergencySignDTO], error) {
	answer := func(outcome string, choices ...ChoicePatientDTO) (*rest.Body[EmergencySignDTO], error) {
		return rest.OK(EmergencySignDTO{Guidance: callEmergencyNumber, Alert: outcome, Patients: append([]ChoicePatientDTO{}, choices...)})
	}

	asker, err := f.AskerOf(ctx, acc, care.Audience(in.Body.As))
	if err != nil {
		return nil, err
	}
	if asker.Audience == care.WorkAudience {
		return answer(alertNotNeeded)
	}

	about := asker.About[0]
	switch {
	case in.Body.PatientID != nil:
		chosen, isTheirs := asker.Find(*in.Body.PatientID)
		if !isTheirs {
			return nil, f.refuseStranger(ctx, acc, *in.Body.PatientID)
		}
		about = chosen
	case len(asker.About) > 1:
		var choices []ChoicePatientDTO
		for _, candidate := range asker.About {
			choices = append(choices, ChoicePatientDTO{ID: candidate.Patient.ID, FullName: care.PatientName(candidate.Patient)})
		}
		return answer(alertChoosePatient, choices...)
	}

	episode, err := f.DB.TreatmentEpisode.Query().Where(
		treatmentepisode.PatientIDEQ(about.Patient.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted),
	).Order(ent.Desc(treatmentepisode.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return answer(alertNoEpisode)
	}
	if err != nil {
		return nil, err
	}

	cs := &care.Case{Patient: about.Patient, Episode: episode}
	said := alertReport{Symptoms: in.Body.Symptoms, Source: alert.SourceChatbot}
	if err := f.raiseChatAlert(ctx, asker.Actor(about), cs, in.Body.ClientKey, said); err != nil {
		return nil, err
	}
	return answer(alertSent)
}

func (f *Feature) refuseStranger(ctx context.Context, acc *ent.Account, patientID uuid.UUID) error {
	stranger, err := f.DB.Patient.Get(ctx, patientID)
	if ent.IsNotFound(err) {
		return rbac.ErrForbidden
	}
	if err != nil {
		return err
	}
	return f.Refuse(ctx, acc, stranger, "patient", patientID)
}

func (f *Feature) raiseChatAlert(
	ctx context.Context, actor care.Actor, cs *care.Case, clientKey uuid.UUID, said alertReport,
) error {
	ctx = audit.MayWait(ctx)
	reporterID := actor.Account.ID

	_, err := f.Once(ctx, reporterID, clientKey, "alert.chatbot", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		stored, err := f.storeAlert(ctx, db, reporterID, cs, said)
		if err != nil {
			return uuid.Nil, err
		}
		details := map[string]any{"source": string(said.Source)}
		if err := f.LogWith(ctx, db, actor, cs, "alert.reported", "alert", stored.ID, details); err != nil {
			return uuid.Nil, err
		}
		if err := f.tellAboutAlert(ctx, db, cs, stored); err != nil {
			return uuid.Nil, err
		}
		return stored.ID, f.tellRelativesOfAnEmergency(ctx, db, cs, reporterID)
	})
	return err
}

func (f *Feature) tellRelativesOfAnEmergency(ctx context.Context, db *ent.Client, cs *care.Case, reporterID int64) error {
	linked, err := f.Caregivers.LinkedTo(ctx, db, cs.Patient.ID)
	if err != nil {
		return err
	}
	others := slices.DeleteFunc(linked, func(id int64) bool { return id == reporterID })
	news := care.Notice{
		Type: "alert.emergency_reported", Title: "Có báo cấp cứu",
		Body: "Có báo cấp cứu về người bệnh bạn đang liên kết. Mở ứng dụng để xem số cần gọi.",
	}
	return f.Tell(ctx, db, news, others...)
}
