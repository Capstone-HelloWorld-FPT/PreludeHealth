// Package treatment holds the examinations, the roadmap from its draft on, how its exercises go at the clinic and at
// home, and the alerts that stop them.
package treatment

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
	// Library finds the passages a roadmap can cite. Nil when the search isn't set up.
	Library   *guidelines.Searcher
	MayCallAI func(model string) bool
}

func (f *Feature) Register(grp *huma.Group) {
	const examinations, roadmaps, proposals, training, alerts = "Examinations", "Roadmaps", "Proposals", "Training", "Alerts"
	rest.Add(grp, roadmaps, "roadmap-current", http.MethodGet, "/episodes/{id}/roadmap", "Show the roadmap in use", 200, f.current)
	rest.Add(grp, roadmaps, "roadmap-versions-list", http.MethodGet, "/episodes/{id}/roadmap-versions", "List a roadmap's versions", 200, f.versions)
	rest.Add(grp, roadmaps, "roadmap-versions-get", http.MethodGet, "/roadmap-versions/{id}", "Compare a version with the one in use", 200, f.version)
	rest.Add(grp, roadmaps, "roadmap-versions-decide", http.MethodPut, "/roadmap-versions/{id}/decision", "Approve or reject a draft", 200, f.decide)
	rest.Add(grp, roadmaps, "roadmap-versions-pause", http.MethodPut, "/roadmap-versions/{id}/pause", "Pause the roadmap in use", 200, f.pause)
	rest.Add(grp, roadmaps, "roadmap-versions-resume", http.MethodDelete, "/roadmap-versions/{id}/pause", "Resume a paused roadmap", 200, f.resume)
	rest.Add(grp, roadmaps, "roadmap-versions-review", http.MethodPut, "/roadmap-versions/{id}/review", "Keep the roadmap as it is after looking again", 200, f.review)
	rest.Add(grp, roadmaps, "treatment-consents-record", http.MethodPost, "/roadmap-versions/{id}/treatment-consents", "Record what the patient decided", 201, f.recordConsent)
	rest.Add(grp, roadmaps, "treatment-consents-send-code", http.MethodPost, "/roadmap-versions/{id}/signing-codes", "Email a code to whoever decides, to sign with", 204, f.sendSigningCode)
	rest.Add(grp, roadmaps, "clinic-consent-decide", http.MethodPut, "/roadmap-versions/{id}/clinic-consent", "Decide for a patient who can't and has nobody", 200, f.decideForClinic)
	rest.Add(grp, roadmaps, "waiting-clinic-consents", http.MethodGet, "/waiting-clinic-consents", "List the roadmaps the clinic has to decide about", 200, f.waitingClinicConsents)
	rest.Add(grp, roadmaps, "exercise-options", http.MethodGet, "/episodes/{id}/exercise-options", "Group the exercises for a new roadmap", 200, f.options)
	rest.Add(grp, roadmaps, "exercise-sources", http.MethodGet, "/episodes/{id}/exercise-sources", "Find guideline passages about exercises", 200, f.sources)
	rest.Add(grp, roadmaps, "roadmap-drafts-create", http.MethodPost, "/episodes/{id}/roadmap-drafts", "Draft a roadmap", 201, f.createDraft)
	rest.Add(grp, roadmaps, "roadmap-suggestions-create", http.MethodPost, "/episodes/{id}/roadmap-suggestions", "Ask an AI to draft a roadmap", 201, f.suggest)
	rest.Add(grp, roadmaps, "roadmap-drafts-change", http.MethodPut, "/roadmap-versions/{id}/items", "Change the exercises of a draft", 200, f.changeDraft)
	rest.Add(grp, training, "exercise-results-list", http.MethodGet, "/episodes/{id}/exercise-results", "Show how the exercises went", 200, f.results)
	rest.Add(grp, training, "therapy-sessions-open", http.MethodGet, "/therapy-sessions/{id}/work", "Open a therapy session", 200, f.sessionWork)
	rest.Add(grp, training, "therapy-sessions-record", http.MethodPut, "/therapy-sessions/{id}/record", "Record how a therapy session went", 200, f.recordSession)
	rest.Add(grp, training, "therapy-sessions-correct", http.MethodPost, "/therapy-sessions/{id}/record-versions", "Correct a session's record", 201, f.correctSession)
	rest.Add(grp, training, "therapy-sessions-record-versions", http.MethodGet, "/therapy-sessions/{id}/record-versions", "List what a session's record said before", 200, f.recordVersions)
	rest.Add(grp, training, "my-exercises", http.MethodGet, "/me/exercises", "Show the caller's exercises at home", 200, f.myExercises)
	rest.Add(grp, training, "my-exercises-record", http.MethodPost, "/me/exercises/{id}/results", "Record an exercise done at home", 201, f.recordAtHome)
	rest.Add(grp, training, "my-home", http.MethodGet, "/me/home", "Say which home page I get", 200, f.home)
	rest.Add(grp, training, "patient-exercises", http.MethodGet, "/patients/{id}/exercises", "Show a relative's exercises at home", 200, f.patientExercises)
	rest.Add(grp, training, "patient-record", http.MethodGet, "/patients/{id}/record", "Show a patient's record to their side", 200, f.patientRecord)
	rest.Add(grp, training, "patient-exercises-record", http.MethodPost, "/patients/{id}/exercises/{item}/results", "Mark an exercise for a relative", 201, f.recordForPatient)
	rest.Add(grp, alerts, "alerts-list", http.MethodGet, "/alerts", "List who feels unwell", 200, f.listAlerts)
	rest.Add(grp, alerts, "episode-alerts-list", http.MethodGet, "/episodes/{id}/alerts", "List the newest reports about one treatment", 200, f.listEpisodeAlerts)
	rest.Add(grp, alerts, "alerts-report", http.MethodPost, "/episodes/{id}/alerts", "Report that the patient feels unwell", 201, f.report)
	rest.Add(grp, alerts, "chat-emergency-signs", http.MethodPost, "/chat/emergency-signs", "Raise an alert for an emergency sign told to the assistant", 200, f.reportEmergencySign)
	rest.Add(grp, "Chat", "chat-context", http.MethodGet, "/patients/{id}/chat-context", "Show the de-identified data the assistant may use", 200, f.chatContext)
	rest.Add(grp, alerts, "alerts-close", http.MethodPut, "/alerts/{id}/closure", "Record what was done, and allow exercises again", 200, f.closeAlert)
	rest.Add(grp, examinations, "examinations-list", http.MethodGet, "/episodes/{id}/examinations", "List an episode's examinations", 200, f.listExaminations)
	rest.Add(grp, examinations, "examinations-record", http.MethodPost, "/episodes/{id}/examinations", "Record an examination, and complete its visit", 201, f.examine)
	rest.Add(grp, examinations, "examinations-see", http.MethodPut, "/examinations/{id}/view", "Note that the caller opened an examination", 204, f.seeExamination)
	rest.Add(grp, examinations, "scores-list", http.MethodGet, "/episodes/{id}/scores", "List an episode's Barthel and FIM scores", 200, f.listScores)
	rest.Add(grp, examinations, "treatment-goals-list", http.MethodGet, "/episodes/{id}/treatment-goals", "List the versions of an episode's goals", 200, f.listGoals)
	rest.Add(grp, examinations, "treatment-goals-set", http.MethodPost, "/episodes/{id}/treatment-goals", "Set the goals, or propose them to the main doctor", 201, f.setGoals)
	rest.Add(grp, examinations, "examinations-decide-stage", http.MethodPut, "/examinations/{id}/clinical-stage", "Confirm or reject a covering doctor's stage", 200, f.decideStage)
	rest.Add(grp, examinations, "examinations-decide-time-stage", http.MethodPut, "/examinations/{id}/time-stage", "Confirm or reject the time stage a covering doctor set", 200, f.decideTimeStage)
	rest.Add(grp, roadmaps, "waiting-decisions", http.MethodGet, "/me/waiting-decisions", "List the drafts and stages waiting for the main doctor", 200, f.waitingDecisions)

	rest.Add(grp, proposals, "proposals-list", http.MethodGet, "/proposals", "List therapists' proposals", 200, f.listProposals)
	rest.Add(grp, proposals, "proposals-send", http.MethodPost, "/episodes/{id}/proposals", "Propose a change to the main doctor", 201, f.sendProposal)
	rest.Add(grp, proposals, "proposals-decide", http.MethodPut, "/proposals/{id}/decision", "Accept or reject a proposal", 200, f.decideProposal)
}

var approver = care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsApprove}

// openVersion checks that the account is one of the parties of the version's patient.
func (f *Feature) openVersion(
	ctx context.Context, acc *ent.Account, id uuid.UUID, allowed ...care.Party,
) (care.Actor, *care.Case, *ent.RoadmapVersion, error) {
	version, err := f.DB.RoadmapVersion.Get(ctx, id)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	cs, err := f.Case(ctx, f.DB, version.EpisodeID)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "roadmap_version", id, allowed...)
	return actor, cs, version, err
}

// openEpisode is openVersion for an episode.
func (f *Feature) openEpisode(ctx context.Context, acc *ent.Account, id uuid.UUID, allowed ...care.Party) (care.Actor, *care.Case, error) {
	cs, err := f.Case(ctx, f.DB, id)
	if err != nil {
		return care.Actor{}, nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "treatment_episode", id, allowed...)
	return actor, cs, err
}

func (f *Feature) openDraftEpisode(ctx context.Context, acc *ent.Account, id uuid.UUID) (care.Actor, *care.Case, error) {
	actor, cs, err := f.openEpisode(ctx, acc, id, approver)
	if err == nil && !seesDrafts(actor) {
		err = f.Refuse(ctx, acc, cs.Patient, "treatment_episode", id)
	}
	return actor, cs, err
}

func (f *Feature) openDraftVersion(
	ctx context.Context, acc *ent.Account, id uuid.UUID,
) (care.Actor, *care.Case, *ent.RoadmapVersion, error) {
	actor, cs, version, err := f.openVersion(ctx, acc, id, approver)
	if err == nil && !seesDrafts(actor) {
		err = f.Refuse(ctx, acc, cs.Patient, "roadmap_version", id)
	}
	return actor, cs, version, err
}

// tellTreatingSide tells the main doctor, the therapists and the patient's side.
func (f *Feature) tellTreatingSide(ctx context.Context, db *ent.Client, cs *care.Case, n care.Notice) error {
	if err := f.tellStaff(ctx, db, cs, n); err != nil {
		return err
	}
	_, err := f.TellPatientSide(ctx, db, cs.Patient, care.RoadmapGroup, n)
	return err
}

func (f *Feature) tellStaff(ctx context.Context, db *ent.Client, cs *care.Case, n care.Notice) error {
	staff, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, n, append(staff, doctor)...)
}
