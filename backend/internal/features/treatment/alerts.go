package treatment

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/alert"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

// urgentSymptoms need 113 at once, such as a stroke or a heart attack: E1 (the first three) to E6. They have no setting,
// so nobody can lower them. The clinic decides the level of any other symptom. No AI decides this.
var urgentSymptoms = []string{
	"face_droop", "weakness", "speech", "chest_or_breath", "faint_or_seizure", "choking", "fracture", "confusion",
}

// levelOf is the most serious level among the symptoms.
func levelOf(ctx context.Context, db *ent.Client, symptoms []string) (alert.Level, error) {
	highest := alert.LevelNote
	for _, symptom := range symptoms {
		if slices.Contains(urgentSymptoms, symptom) {
			return alert.LevelUrgent, nil
		}
		word, err := settings.Word(ctx, db, settings.SignLevelKey(symptom))
		if err != nil {
			return "", err
		}
		highest = higher(highest, alert.Level(word))
	}
	return highest, nil
}

func higher(a, b alert.Level) alert.Level {
	order := []alert.Level{alert.LevelNote, alert.LevelAttention, alert.LevelUrgent}
	return order[max(slices.Index(order, a), slices.Index(order, b))]
}

// openAlert is the one that stops every exercise of the episode, or nil.
func openAlert(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*ent.Alert, error) {
	open, err := db.Alert.Query().Where(alert.EpisodeIDEQ(episodeID), alert.ClosedAtIsNil()).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return open, err
}

type AlertDTO struct {
	ID           uuid.UUID       `json:"id"`
	EpisodeID    uuid.UUID       `json:"episode_id"`
	Patient      care.PatientRef `json:"patient"`
	Phone        *string         `json:"phone"`
	Level        string          `json:"level" enum:"urgent,attention,note" doc:"A note is only recorded, and stops no exercise"`
	Symptoms     []string        `json:"symptoms"`
	Note         *string         `json:"note"`
	ReportedBy   care.AccountRef `json:"reported_by"`
	ReportedAt   time.Time       `json:"reported_at" doc:"The last time somebody reported it"`
	Source       string          `json:"source" enum:"app,chatbot" doc:"Where the last report came from"`
	Guidance     *string         `json:"guidance" doc:"What to do at once, for an urgent one"`
	IsFalseAlarm bool            `json:"is_false_alarm"`
	Outcome      *string         `json:"outcome"`
	ClosedAt     *time.Time      `json:"closed_at"`
	MayClose     bool            `json:"may_close" doc:"Whether the caller is the main doctor, who closes it"`
}

// urgentGuidance is what anybody does about an urgent sign. The clinic isn't an emergency service.
const urgentGuidance = "Gọi 113 ngay. Sơ cứu và chuyển người bệnh đến bệnh viện, không tiếp tục tập."

// toAlertDTO needs the reporter loaded.
func toAlertDTO(a *ent.Alert, patient *ent.Patient) AlertDTO {
	var guidance *string
	if a.Level == alert.LevelUrgent {
		text := urgentGuidance
		guidance = &text
	}
	return AlertDTO{
		Guidance: guidance,
		ID:       a.ID, EpisodeID: a.EpisodeID, Patient: care.ToPatientRef(patient), Phone: patient.Phone, Level: string(a.Level),
		Symptoms: a.Symptoms, Note: a.Note, ReportedBy: care.ToAccountRef(a.Edges.Reporter), ReportedAt: a.ReportedAt,
		Source: string(a.Source), IsFalseAlarm: a.IsFalseAlarm, Outcome: a.Outcome, ClosedAt: a.ClosedAt,
	}
}

type alertsBody struct {
	Alerts []AlertDTO `json:"alerts" doc:"Open ones, the urgent ones first"`
}

// listAlerts shows the open alerts of the patients the account treats, or everybody's to whoever sees every roadmap.
func (f *Feature) listAlerts(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[alertsBody], error) {
	query := f.DB.Alert.Query().Where(alert.ClosedAtIsNil()).Order(ent.Asc(alert.FieldReportedAt)).WithReporter().
		WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() })
	seesAll, err := f.Holds(ctx, acc, rbac.RoadmapsViewAll)
	if err != nil {
		return nil, err
	}
	if !seesAll {
		if err := f.RequirePermission(ctx, acc, rbac.RoadmapsView); err != nil {
			return nil, err
		}
		query.Where(alert.HasEpisodeWith(treatmentepisode.Or(care.TreatsAsDoctor(acc.ID), care.TreatsAsTherapist(acc.ID))))
	}
	query.Where(alert.HasEpisodeWith(treatmentepisode.HasPatientWith(care.NotOwn(acc.ID))))
	if err := f.LogListView(ctx, acc, "alerts"); err != nil {
		return nil, err
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	out := []AlertDTO{}
	for _, row := range rows {
		dto := toAlertDTO(row, row.Edges.Episode.Edges.Patient)
		if _, dto.MayClose, err = f.Find(ctx, acc, row.Edges.Episode.Edges.Patient, approver); err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	slices.SortStableFunc(out, func(a, b AlertDTO) int { return strings.Compare(b.Level, a.Level) })
	return rest.OK(alertsBody{out})
}

// listEpisodeAlerts shows the newest reports about one treatment, also those that were only recorded.
func (f *Feature) listEpisodeAlerts(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[episodeAlertsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, viewers...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	rows, err := f.DB.Alert.Query().Where(alert.EpisodeIDEQ(in.ID)).Order(ent.Desc(alert.FieldReportedAt)).
		Limit(maxEpisodeAlerts).WithReporter().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AlertDTO, len(rows))
	for i, row := range rows {
		out[i] = toAlertDTO(row, cs.Patient)
	}
	return rest.OK(episodeAlertsBody{out})
}

const maxEpisodeAlerts = 20

type episodeAlertsBody struct {
	Alerts []AlertDTO `json:"alerts" doc:"The newest 20, open or closed"`
}

type alertBody struct {
	Alert AlertDTO `json:"alert"`
}

func (f *Feature) showAlert(ctx context.Context, id uuid.UUID, cs *care.Case) (*rest.Body[alertBody], error) {
	row, err := f.DB.Alert.Query().Where(alert.IDEQ(id)).WithReporter().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(alertBody{toAlertDTO(row, cs.Patient)})
}

type ReportInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		Symptoms  []string  `json:"symptoms" minItems:"1" maxItems:"20" enum:"face_droop,weakness,speech,chest_or_breath,faint_or_seizure,choking,fracture,confusion,fall,pain,dizziness,fatigue,other"`
		Note      string    `json:"note,omitempty" maxLength:"1000"`
	}
}

type alertReport struct {
	Symptoms []string
	Note     string
	Source   alert.Source
}

// report stops every exercise at once, unless the clinic only wants such a sign recorded. Whoever reports again about the same patient adds to the open alert.
func (f *Feature) report(ctx context.Context, acc *ent.Account, in *ReportInput) (*rest.Body[alertBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID.ID,
		care.Party{Relation: care.Decider}, care.Party{Relation: care.Patient},
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsApprove},
		care.Party{Relation: care.Therapist, Permission: rbac.TherapySessionsRecord},
		care.Party{Relation: care.CoveringTherapist, Permission: rbac.TherapySessionsRecord},
		care.Party{Relation: care.AssessingTherapist, Permission: rbac.TherapySessionsRecord})
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "alert.report", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		said := alertReport{Symptoms: in.Body.Symptoms, Note: in.Body.Note, Source: alert.SourceApp}
		stored, err := f.storeAlert(ctx, db, acc.ID, cs, said)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, cs, "alert.reported", "alert", stored.ID); err != nil {
			return uuid.Nil, err
		}
		return stored.ID, f.tellAboutAlert(ctx, db, cs, stored)
	})
	if err != nil {
		return nil, err
	}
	return f.showAlert(ctx, id, cs)
}

func (f *Feature) storeAlert(ctx context.Context, db *ent.Client, accountID int64, cs *care.Case, said alertReport) (*ent.Alert, error) {
	symptoms := slices.Compact(slices.Sorted(slices.Values(said.Symptoms)))
	note := textOrNil(said.Note)
	level, err := levelOf(ctx, db, symptoms)
	if err != nil {
		return nil, err
	}
	open, err := openAlert(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	if open == nil {
		create := db.Alert.Create().SetEpisodeID(cs.Episode.ID).SetLevel(level).SetSymptoms(symptoms).SetNillableNote(note).
			SetReportedBy(accountID).SetReportedAt(f.Now()).SetCreatedAt(f.Now()).SetSource(said.Source)
		if level == alert.LevelNote {
			create.SetClosedAt(f.Now())
		}
		return create.Save(ctx)
	}
	level = higher(level, open.Level)
	symptoms = slices.Compact(slices.Sorted(slices.Values(append(symptoms, open.Symptoms...))))
	if open.Note != nil && note != nil {
		*note = *open.Note + "\n" + *note
	}
	update := open.Update().SetLevel(level).SetSymptoms(symptoms).SetNillableNote(note).
		SetReportedBy(accountID).SetReportedAt(f.Now()).SetSource(said.Source)
	if level != open.Level {
		update.ClearEscalatedAt()
	}
	return update.Save(ctx)
}

// tellAboutAlert tells nobody about a sign that is only recorded. It also tells those who see every roadmap when it is urgent, or when the main doctor isn't here.
func (f *Feature) tellAboutAlert(ctx context.Context, db *ent.Client, cs *care.Case, a *ent.Alert) error {
	if a.Level == alert.LevelNote {
		return nil
	}
	news := care.Notice{Type: "alert.reported", Title: "Người bệnh thấy không ổn", Body: "Một người bệnh báo thấy không ổn. Mở ứng dụng để xem ngay."}
	if a.Level == alert.LevelUrgent {
		news.Title = "KHẨN CẤP: người bệnh thấy không ổn"
	}
	if err := f.tellStaff(ctx, db, cs, news); err != nil {
		return err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	isHere := false
	if doctor != 0 {
		if isHere, err = f.Shifts.IsWorking(ctx, db, doctor, f.Now()); err != nil {
			return err
		}
	}
	if isHere && a.Level != alert.LevelUrgent {
		return nil
	}
	holders, err := f.HolderIDs(ctx, db, rbac.RoadmapsViewAll)
	if err != nil {
		return err
	}
	// Those who treat the patient know already.
	told, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	told = append(told, doctor)
	return f.Tell(ctx, db, news, slices.DeleteFunc(holders, func(id int64) bool { return slices.Contains(told, id) })...)
}

// Escalate tells those who see every roadmap once about an alert that is still open after the clinic's limit.
func (f *Feature) Escalate(ctx context.Context) error {
	for level, key := range map[alert.Level]string{
		alert.LevelUrgent: "alert_urgent_result_minutes", alert.LevelAttention: "alert_caution_accept_minutes",
	} {
		minutes, isSet, err := settings.NumberIfSet(ctx, f.DB, key)
		if err != nil {
			return err
		}
		if !isSet {
			continue
		}
		isLate := alert.And(alert.LevelEQ(level), alert.ClosedAtIsNil(), alert.EscalatedAtIsNil(),
			alert.CreatedAtLTE(f.Now().Add(-time.Duration(minutes)*time.Minute)))
		late, err := f.DB.Alert.Query().Where(isLate).All(ctx)
		if err != nil {
			return err
		}
		for _, a := range late {
			err := f.InTx(ctx, func(db *ent.Client) error {
				// Skip one that was closed, or that another server told about, in the meantime.
				told, err := db.Alert.Update().Where(alert.IDEQ(a.ID), isLate).SetEscalatedAt(f.Now()).Save(ctx)
				if err != nil || told == 0 {
					return err
				}
				return f.TellHolders(ctx, db, care.Notice{
					Type: "alert.late", Title: "Cảnh báo quá hạn chưa xử lý",
					Body: "Một người bệnh báo thấy không ổn mà chưa được xử lý. Mở ứng dụng để xem ngay.",
				}, rbac.RoadmapsViewAll)
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

type CloseAlertInput struct {
	rest.ID
	Body struct {
		Outcome      string `json:"outcome" minLength:"1" pattern:"\\S" maxLength:"2000" doc:"What the doctor found and did"`
		IsFalseAlarm bool   `json:"is_false_alarm"`
	}
}

// closeAlert opens the exercises again. After an urgent one the patient must have been examined, unless it was a false
// alarm.
func (f *Feature) closeAlert(ctx context.Context, acc *ent.Account, in *CloseAlertInput) (*rest.Body[alertBody], error) {
	row, err := f.DB.Alert.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, row.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "alert", row.ID, approver)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		open, err := db.Alert.Get(ctx, row.ID)
		if err != nil || open.ClosedAt != nil {
			return err
		}
		if open.Level == alert.LevelUrgent && !in.Body.IsFalseAlarm {
			examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
			if err != nil {
				return err
			}
			if examination == nil || !examination.RecordedAt.After(open.ReportedAt) {
				return rest.Refuse("not_examined", "Hãy khám người bệnh trước, hoặc xác nhận đây là báo nhầm.")
			}
		}
		err = open.Update().SetOutcome(strings.TrimSpace(in.Body.Outcome)).SetIsFalseAlarm(in.Body.IsFalseAlarm).
			SetClosedBy(acc.ID).SetClosedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "alert.closed", "alert", open.ID); err != nil {
			return err
		}
		return f.tellTreatingSide(ctx, db, cs, care.Notice{
			Type: "alert.closed", Title: "Bác sĩ đã xem báo cáo", Body: "Bác sĩ đã xử lý lần báo thấy không ổn. Mở ứng dụng để xem.",
		})
	})
	if err != nil {
		return nil, err
	}
	return f.showAlert(ctx, row.ID, cs)
}

// trainable is the roadmap in use if the patient may exercise now, or the refusal that says why not.
func (f *Feature) trainable(ctx context.Context, db *ent.Client, cs *care.Case) (*ent.RoadmapVersion, error) {
	version, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return nil, rest.Refuse("no_roadmap", "Chưa có lộ trình nào được duyệt.")
	}
	open, err := openAlert(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	if open != nil {
		return version, rest.Refuse("alert_open", "Người bệnh báo thấy không ổn. Bác sĩ chính cần xem xét trước.")
	}
	if err := cs.RequireActive(); err != nil {
		return version, err
	}
	if version.PausedAt != nil {
		return version, rest.Refuse("roadmap_paused", "Lộ trình đang tạm dừng.")
	}
	consent, err := care.LatestConsent(ctx, db, version)
	if err != nil {
		return nil, err
	}
	isInForce, err := f.isInForce(ctx, db, cs.Patient.ID, consent)
	if err != nil {
		return nil, err
	}
	if version.Status != roadmapversion.StatusApproved || !isInForce {
		return version, rest.Refuse("not_agreed", "Người bệnh chưa đồng ý điều trị theo lộ trình này.")
	}
	return version, nil
}
