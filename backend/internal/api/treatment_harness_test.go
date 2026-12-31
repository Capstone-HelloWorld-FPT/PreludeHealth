package api_test

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/clinicsetting"
	"preludehealth/backend/ent/notification"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

var ctx = context.Background()

// What each kind of staff holds in these tests. The clinic decides its own roles.
var (
	doctorMay = []rbac.Permission{
		rbac.RoadmapsView, rbac.RoadmapsApprove, rbac.TherapyOrdersManage, rbac.ProposalsDecide, rbac.VisitsManage,
		rbac.HandoversWrite, rbac.DataBreachesReport,
	}
	therapistMay = []rbac.Permission{rbac.RoadmapsView, rbac.ProposalsSend, rbac.HandoversWrite, rbac.DataBreachesReport}
	deskMay      = []rbac.Permission{
		rbac.AppointmentsManage, rbac.AppointmentsStaffAssign, rbac.TreatmentConsentsRecord, rbac.DataBreachesReport,
	}
	headMay = []rbac.Permission{
		rbac.RoadmapsViewAll, rbac.DoctorChangesDecide, rbac.AppointmentsCoversAssign, rbac.TreatmentConsentsDecide,
		rbac.ClosuresDecide, rbac.ClinicClinicalSettingsManage, rbac.DataBreachesConclude,
	}
	adminMay = []rbac.Permission{rbac.ClinicSettingsManage, rbac.DataBreachesReport, rbac.DataBreachesManage}
)

type person struct {
	id    int64
	token string
}

func (a *app) person(may ...rbac.Permission) person {
	a.Helper()
	id, token := a.signUp(uuid.NewString() + "@example.test")
	for _, permission := range may {
		a.db.PermissionNode.Create().SetSubjectType(permissionnode.SubjectTypeAccount).SetSubjectID(id).
			SetNode(string(permission)).ExecX(ctx)
	}
	return person{id, token}
}

func (a *app) takeAwayPermissions(who person) {
	a.db.PermissionNode.Delete().Where(permissionnode.SubjectIDEQ(who.id)).ExecX(ctx)
}

func (a *app) doctor(extra ...rbac.Permission) person {
	a.Helper()
	who := a.person(append(extra, doctorMay...)...)
	a.db.Doctor.Create().SetAccountID(who.id).SetMaxPatients(10).ExecX(ctx)
	a.registerPractice(who)
	return who
}

func (a *app) therapist(skill therapistskill.Skill) person {
	a.Helper()
	who := a.person(therapistMay...)
	a.db.TherapistSkill.Create().SetTherapistID(who.id).SetSkill(skill).ExecX(ctx)
	a.registerPractice(who)
	return who
}

func (a *app) registerPractice(who person) {
	a.db.PracticeRegistration.Create().SetAccountID(who.id).SetVersionNo(1).SetEmployment(practiceregistration.EmploymentPermanent).
		SetLicenseNo("1").SetScope("Phục hồi chức năng").SetHours(wholeWeek()).
		SetCompletedOn(a.clinic.Today()).SetCreatedBy(who.id).ExecX(ctx)
}

// wholeWeek is registered hours that never stand in the way of a shift.
func wholeWeek() []schema.PracticeHours {
	hours := make([]schema.PracticeHours, 7)
	for i := range hours {
		hours[i] = schema.PracticeHours{Place: "clinic", Weekday: i + 1, StartsAt: "00:00", EndsAt: "23:59"}
	}
	return hours
}

func (a *app) get(who person, path string) response {
	a.Helper()
	return a.send("GET", path, who.token, nil)
}

func (a *app) post(who person, path string, body M) response {
	a.Helper()
	return a.send("POST", path, who.token, body)
}

func (a *app) patch(who person, path string, body M) response {
	a.Helper()
	return a.send("PATCH", path, who.token, body)
}

// put sends it twice when it succeeds: the second time must answer the same and leave no new log entry or notice.
func (a *app) put(who person, path string, body M) response {
	a.Helper()
	first := a.send("PUT", path, who.token, body)
	if first.Code >= 300 {
		return first
	}
	logs, notices := a.db.AccessLog.Query().CountX(ctx), a.db.Notification.Query().CountX(ctx)
	again := a.send("PUT", path, who.token, body)
	if again.Code != first.Code || again.Body.String() != first.Body.String() {
		a.Fatalf("PUT %s twice answered differently:\n%s\n%s", path, first.Body, again.Body)
	}
	if a.db.AccessLog.Query().CountX(ctx) != logs || a.db.Notification.Query().CountX(ctx) != notices {
		a.Fatalf("PUT %s twice logged or told somebody twice", path)
	}
	return first
}

func (a *app) delete(who person, path string) response {
	a.Helper()
	return a.send("DELETE", path, who.token, nil)
}

// refused wants a 409 with this code.
func (r response) refused(code string) {
	r.t.Helper()
	if got := r.want(409).get("code"); got != code {
		r.t.Fatalf("refused with %v, want %s", got, code)
	}
}

func (r response) id(path string) uuid.UUID {
	r.t.Helper()
	return uuid.MustParse(r.get(path).(string))
}

// is wants this value in the body.
func (r response) is(path string, want any) response {
	r.t.Helper()
	if number, ok := want.(int); ok {
		want = float64(number)
	}
	if number, ok := want.(int64); ok {
		want = float64(number)
	}
	if id, ok := want.(uuid.UUID); ok {
		want = id.String()
	}
	if got := r.get(path); got != want {
		r.t.Fatalf("%s is %v, want %v", path, got, want)
	}
	return r
}

// has wants this many entries in a list.
func (r response) has(path string, count int) response {
	r.t.Helper()
	if got := len(r.get(path).([]any)); got != count {
		r.t.Fatalf("%s has %d entries, want %d: %s", path, got, count, r.Body)
	}
	return r
}

func (a *app) check(ok bool, message string) {
	a.Helper()
	if !ok {
		a.Fatal(message)
	}
}

func (a *app) noError(err error) {
	a.Helper()
	if err != nil {
		a.Fatal(err)
	}
}

func (a *app) set(key, value string) {
	saved := a.db.ClinicSetting.Query().Where(clinicsetting.KeyEQ(key)).CountX(ctx)
	by := a.db.Account.Query().FirstIDX(ctx)
	a.db.ClinicSetting.Create().SetKey(key).SetVersionNo(saved + 1).SetValue([]byte(value)).SetChangedBy(by).ExecX(ctx)
}

// told is the types of notice this account got, oldest first.
func (a *app) told(who person) []string {
	return a.db.Notification.Query().Where(notification.AccountIDEQ(who.id)).Order(ent.Asc(notification.FieldID)).
		Select(notification.FieldType).StringsX(ctx)
}

// hears counts the notices of this type that the account got.
func (a *app) hears(who person, kind string) int {
	return a.db.Notification.Query().Where(notification.AccountIDEQ(who.id), notification.TypeEQ(kind)).CountX(ctx)
}

func (a *app) logged(action string) int {
	return a.db.AccessLog.Query().Where(accesslog.ActionEQ(action)).CountX(ctx)
}

// breakLog makes every write to the log fail.
func (a *app) breakLog() {
	a.Helper()
	_, err := a.sql.ExecContext(ctx, "ALTER TABLE access_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
	a.noError(err)
}

const hours = time.Hour

// openSlot confirms a shift with one free slot of half an hour, this long from now.
func (a *app) openSlot(who person, in time.Duration) care.Slot {
	return a.openSlotAt(who, a.clinic.Now().Truncate(time.Second).Add(in))
}

func (a *app) openSlotAt(who person, at time.Time) care.Slot {
	shift := a.db.Shift.Create().SetAccountID(who.id).SetStartsAt(at).SetEndsAt(at.Add(30 * time.Minute)).
		SetSlotMinutes(30).SetPlaces(1).SetConfirmedAt(a.clinic.Now()).SetCreatedBy(who.id).SaveX(ctx)
	return care.Slot{ShiftID: shift.ID, AccountID: who.id, StartsAt: shift.StartsAt, EndsAt: shift.EndsAt, Places: 1}
}

// group says how the fixed rules group each exercise from now on.
func (a *app) group(group care.FitGroup, techniques ...uuid.UUID) {
	if a.fakes.Fits == nil {
		a.fakes.Fits = make(map[uuid.UUID]care.ExerciseFit)
	}
	for _, id := range techniques {
		a.fakes.Fits[id] = care.ExerciseFit{Group: group}
	}
}

func (a *app) technique(name string) uuid.UUID {
	return a.db.Technique.Create().SetCode(uuid.NewString()[:8]).SetName(name).SetSkill("physical").SaveX(ctx).ID
}

// passage is one passage of a published guideline to cite, and the revision it belongs to.
func (a *app) passage() (int64, *ent.GuidelineRevision) {
	a.Helper()
	day := a.clinic.Today().AddDate(-1, 0, 0)
	document := a.db.Guideline.Create().SetDocumentNumber("3109/QĐ-BYT").SetTitle("Quy trình phục hồi chức năng").
		SetKind("procedure").SetIssuedOn(day).SetIssuedYear(day.Year()).SetEffectiveOn(day).SaveX(ctx)
	file := a.db.GuidelineFile.Create().SetGuidelineID(document.ID).SetSha256(strings.Repeat("a", 64)).
		SetOriginalName("a.pdf").SetSizeBytes(1).SetPageCount(1).SaveX(ctx)
	revision := a.db.GuidelineRevision.Create().SetGuidelineID(document.ID).SetGuidelineFileID(file.ID).SetNumber(1).
		SetStatus("published").SetPublishedAt(day).SetImportKey(uuid.New()).SetEngine("test").SaveX(ctx)
	passage := a.db.GuidelineChunk.Create().SetRevisionID(revision.ID).SetPosition(0).SetHeading("Quy trình 33").
		SetContent("Tập ngồi").SetFirstPage(1).SetLastPage(1).SetSourceBlockIds([]uuid.UUID{}).SaveX(ctx)
	return passage.ID, revision
}

// treated is a patient who uses the application, in treatment for a stroke, examined and with a main doctor.
type treated struct {
	*app
	doctor  person
	account person
	patient *ent.Patient
	episode uuid.UUID
}

func (a *app) treat() *treated {
	a.Helper()
	return a.treatBy(a.doctor())
}

func (a *app) treatBy(doctor person) *treated {
	a.Helper()
	account := a.person()
	patient := a.db.Patient.Create().SetAccountID(account.id).SetFirstName("An").SetLastName("Trần").
		SetContactName("Trần Bình").SetTrainingAddress("12 Đường Thử").SetCreatedBy(doctor.id).SaveX(ctx)
	a.fakes.AppUsers = append(a.fakes.AppUsers, patient.ID)
	episode := a.db.TreatmentEpisode.Create().SetPatientID(patient.ID).SetConditionCode("I63").SaveX(ctx).ID
	a.db.Assignment.Create().SetEpisodeID(episode).SetDoctorID(doctor.id).SetCreatedBy(doctor.id).ExecX(ctx)
	t := &treated{app: a, doctor: doctor, account: account, patient: patient, episode: episode}
	t.examine(false)
	return t
}

func (t *treated) path(rest string) string { return "/api/episodes/" + t.episode.String() + rest }

// examine is the main doctor examining the patient again and finding them fit, unless a new stroke is suspected.
func (t *treated) examine(isNewStrokeSuspected bool) uuid.UUID {
	return t.examinedBy(t.doctor, isNewStrokeSuspected, "spastic", "confirmed")
}

func (t *treated) examinedBy(
	who person, isNewStrokeSuspected bool, stage stageassessment.ClinicalStage, status stageassessment.ClinicalStageStatus,
) uuid.UUID {
	earlier := t.db.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(t.episode)).CountX(ctx)
	record := t.db.ClinicalRecord.Create().SetEpisodeID(t.episode).SetVersionNo(earlier + 1).SetDiagnosis("Nhồi máu não").
		SetIsStroke(true).SetOnsetAt(t.clinic.Now().AddDate(0, 0, -30)).SetStrokeType("ischemic").SetAffectedSide("left").
		SetIsNewStrokeSuspected(isNewStrokeSuspected).SetIsOutpatientFit(!isNewStrokeSuspected).
		SetCreatedBy(who.id).SetRecordedAt(t.clinic.Now()).SaveX(ctx).ID
	t.db.StageAssessment.Create().SetEpisodeID(t.episode).SetClinicalRecordID(record).SetClinicalStage(stage).
		SetClinicalStageStatus(status).SetCreatedBy(who.id).SetRecordedAt(t.clinic.Now()).ExecX(ctx)
	return record
}

// draft has one exercise for each technique, complete except for what a test takes out.
func (t *treated) draft(techniques ...uuid.UUID) uuid.UUID {
	earlier := t.db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(t.episode)).CountX(ctx)
	examination := t.db.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(t.episode)).
		Order(ent.Desc(clinicalrecord.FieldVersionNo)).FirstX(ctx)
	version := t.db.RoadmapVersion.Create().SetEpisodeID(t.episode).SetClinicalRecordID(examination.ID).SetVersionNo(earlier + 1).
		SetCreatedBy(t.doctor.id).SetCreatedAt(t.clinic.Now()).SaveX(ctx).ID
	for i, id := range techniques {
		t.db.RoadmapItem.Create().SetRoadmapVersionID(version).SetTechniqueID(id).SetTitle(t.db.Technique.GetX(ctx, id).Name).
			SetDose("10 phút").SetPosition(i + 1).ExecX(ctx)
	}
	return version
}

func (t *treated) item(version, technique uuid.UUID) *ent.RoadmapItem {
	return t.db.RoadmapItem.Query().
		Where(roadmapitem.RoadmapVersionIDEQ(version), roadmapitem.TechniqueIDEQ(technique)).OnlyX(ctx)
}

func (t *treated) decide(who person, version uuid.UUID, body M) response {
	t.Helper()
	return t.put(who, "/api/roadmap-versions/"+version.String()+"/decision", body)
}

func (t *treated) approve(version uuid.UUID) response {
	t.Helper()
	return t.decide(t.doctor, version, M{"approved": true})
}

// approved drafts and approves a roadmap in which every technique is suitable.
func (t *treated) approved(techniques ...uuid.UUID) uuid.UUID {
	t.Helper()
	t.group(care.FitSuitable, techniques...)
	version := t.draft(techniques...)
	t.approve(version).want(200)
	return version
}

// assign gives the patient a therapist, as the reception would.
func (t *treated) assign(therapist person, skill assignment.Skill) {
	t.db.Assignment.Create().SetEpisodeID(t.episode).SetTherapistID(therapist.id).SetSkill(skill).
		SetCreatedBy(t.doctor.id).ExecX(ctx)
}

func (a *app) allow(who person, permission rbac.Permission) {
	a.db.PermissionNode.Create().SetSubjectType(permissionnode.SubjectTypeAccount).SetSubjectID(who.id).
		SetNode(string(permission)).ExecX(ctx)
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }
