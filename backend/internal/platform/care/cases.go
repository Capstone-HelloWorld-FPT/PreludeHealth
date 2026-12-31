package care

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rest"
)

// Case is a patient and the episode being treated. A first visit has no episode yet.
type Case struct {
	Patient *ent.Patient
	Episode *ent.TreatmentEpisode
}

func (c *Clinic) Case(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*Case, error) {
	episode, err := db.TreatmentEpisode.Query().Where(treatmentepisode.IDEQ(episodeID)).WithPatient().Only(ctx)
	if err != nil {
		return nil, err
	}
	return &Case{Patient: episode.Edges.Patient, Episode: episode}, nil
}

// Lock makes every other change to this episode wait for the caller's transaction, and reads the episode again.
func (cs *Case) Lock(ctx context.Context, db *ent.Client) error {
	episode, err := db.TreatmentEpisode.Query().Where(treatmentepisode.IDEQ(cs.Episode.ID)).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}
	cs.Episode = episode
	return nil
}

func (cs *Case) LockPatient(ctx context.Context, db *ent.Client) error {
	person, err := db.Patient.Query().Where(patient.IDEQ(cs.Patient.ID)).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}
	cs.Patient = person
	return nil
}

// RequireActive refuses while the episode is closed, or interrupted by a hospital stay.
func (cs *Case) RequireActive() error {
	isDead := cs.Patient != nil && cs.Patient.ReportedDeadAt != nil
	if cs.Episode.Status == treatmentepisode.StatusAdmitted && cs.Episode.HospitalizedAt == nil && !isDead {
		return nil
	}
	return rest.Refuse("wrong_state", "Đợt điều trị này hiện không hoạt động.")
}

// RequireOpen refuses once the episode is closed. A hospital stay doesn't matter: the examination that ends it needs a
// visit.
func (cs *Case) RequireOpen() error {
	if cs.Episode.Status == treatmentepisode.StatusAdmitted {
		return nil
	}
	return rest.Refuse("wrong_state", "Đợt điều trị này đã kết thúc.")
}

// RequireNotClosing refuses while the treatment is about to end.
func (cs *Case) RequireNotClosing(ctx context.Context, db *ent.Client) error {
	isClosing, err := db.EpisodeClosure.Query().Where(
		episodeclosure.EpisodeIDEQ(cs.Episode.ID),
		episodeclosure.StatusIn(episodeclosure.StatusPending, episodeclosure.StatusApproved),
	).Exist(ctx)
	if err == nil && isClosing {
		err = rest.Refuse("closing", "Đợt điều trị này sắp kết thúc. Hãy tiếp tục đợt điều trị trước khi đặt lịch.")
	}
	return err
}

// Log records what the actor did to this patient, in the caller's transaction.
func (c *Clinic) Log(ctx context.Context, db *ent.Client, actor Actor, cs *Case, action, entity string, id uuid.UUID) error {
	return c.LogWith(ctx, db, actor, cs, action, entity, id, map[string]any{})
}

// LogWith is Log with details that say nothing about the patient, such as the kind of an order.
func (c *Clinic) LogWith(
	ctx context.Context, db *ent.Client, actor Actor, cs *Case, action, entity string, id uuid.UUID, details map[string]any,
) error {
	entry := audit.By(actor.Account.ID, action).With(details)
	entry.ActorRole = &actor.role
	return c.about(entry, cs, entity, id).Record(ctx, db)
}

// SystemEntry is something that happened to this patient without anybody doing it.
func (c *Clinic) SystemEntry(cs *Case, action, entity string, id uuid.UUID) audit.Entry {
	return c.about(audit.BySystem(action), cs, entity, id)
}

func (c *Clinic) about(entry audit.Entry, cs *Case, entity string, id uuid.UUID) audit.Entry {
	entry.PatientID = &cs.Patient.ID
	if cs.Episode != nil {
		entry.EpisodeID = &cs.Episode.ID
	}
	entry.OccurredAt = c.Now()
	return entry.On(entity, id)
}

// LogView records that somebody who doesn't treat the patient opened the record. Call it before showing anything.
func (c *Clinic) LogView(ctx context.Context, actor Actor, cs *Case, entity string, id uuid.UUID) error {
	// A caregiver's views are logged too: the patient may ask who saw what.
	if !actor.IsOutsider && !actor.Is(Caregiver) {
		return nil
	}
	return c.Log(ctx, c.DB, actor, cs, "record.viewed", entity, id)
}

// LogListView is LogView for a super admin who opens a list of every patient's records.
func (c *Clinic) LogListView(ctx context.Context, acc *ent.Account, list string) error {
	if !c.Checker.IsSuperAdmin(acc) {
		return nil
	}
	role := "super_admin"
	entry := audit.By(acc.ID, "record.viewed").With(map[string]any{"list": list})
	entry.ActorRole, entry.OccurredAt = &role, c.Now()
	return entry.Record(ctx, c.DB)
}

// MainDoctorEverID is who last was the main doctor, also after the treatment ended, or 0.
func MainDoctorEverID(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (int64, error) {
	a, err := db.Assignment.Query().Where(assignment.EpisodeIDEQ(episodeID), assignment.DoctorIDNotNil()).
		Order(ent.Desc(assignment.FieldStartedAt), ent.Desc(assignment.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return *a.DoctorID, nil
}

// MainDoctorID is 0 while the episode has none.
func MainDoctorID(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (int64, error) {
	a, err := db.Assignment.Query().Where(
		assignment.EpisodeIDEQ(episodeID), assignment.EndedAtIsNil(), assignment.DoctorIDNotNil(),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return *a.DoctorID, nil
}

// TherapistIDs are those who treat the patient, without those who only score them.
func TherapistIDs(ctx context.Context, db *ent.Client, episodeID uuid.UUID) ([]int64, error) {
	var ids []int64
	err := db.Assignment.Query().Where(
		assignment.EpisodeIDEQ(episodeID), assignment.EndedAtIsNil(), assignment.TherapistIDNotNil(),
		assignment.IsAssessmentOnlyEQ(false),
	).Select(assignment.FieldTherapistID).Scan(ctx, &ids)
	return ids, err
}

// ApprovedRoadmap is the version in use, paused or not, or nil.
func ApprovedRoadmap(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*ent.RoadmapVersion, error) {
	version, err := db.RoadmapVersion.Query().
		Where(roadmapversion.EpisodeIDEQ(episodeID), roadmapversion.StatusEQ(roadmapversion.StatusApproved)).
		WithApprover().Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return version, err
}

// LatestExamination is nil while nobody has examined the patient.
func LatestExamination(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*ent.ClinicalRecord, error) {
	record, err := db.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(episodeID)).
		Order(ent.Desc(clinicalrecord.FieldVersionNo)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return record, err
}

// ConfirmedStage is the clinical stage the main doctor confirmed last, or empty. What a covering doctor entered changes
// nothing until then.
func ConfirmedStage(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (stageassessment.ClinicalStage, error) {
	latest, err := db.StageAssessment.Query().Where(
		stageassessment.EpisodeIDEQ(episodeID), stageassessment.ClinicalStageNotNil(),
		stageassessment.ClinicalStageStatusEQ(stageassessment.ClinicalStageStatusConfirmed),
	).Order(ent.Desc(stageassessment.FieldRecordedAt, stageassessment.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return *latest.ClinicalStage, nil
}

// RequireRoom: the clinic sets how many episodes each doctor takes. Without a number the doctor gets nobody.
func (c *Clinic) RequireRoom(ctx context.Context, db *ent.Client, doctorID int64) error {
	// Two requests for the last place wait for each other here.
	limits, err := db.Doctor.Query().
		Where(doctor.AccountIDEQ(doctorID), doctor.HasAccountWith(WorksHere())).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return rest.Invalid("doctor_id", "Hãy chọn bác sĩ của phòng khám.")
	}
	if err != nil {
		return err
	}
	// Today in the clinic; a licence is good through its last day.
	isOut, err := OutOfService(ctx, db, doctorID, c.Now())
	if err != nil {
		return err
	}
	if isOut {
		return rest.Refuse("doctor_full", "Bác sĩ này đang tạm ngừng nhận người bệnh.")
	}
	if err := RequireRegistration(ctx, db, doctorID, c.Today()); err != nil {
		return err
	}
	open, err := db.Assignment.Query().Where(assignment.DoctorIDEQ(doctorID), assignment.EndedAtIsNil()).Count(ctx)
	if err == nil && open >= limits.MaxPatients {
		err = rest.Refuse("doctor_full", "Bác sĩ này đã đủ số người bệnh tối đa.")
	}
	return err
}
