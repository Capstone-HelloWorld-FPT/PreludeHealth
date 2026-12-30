package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/treatmentgoals"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/settings"
)

func skillOf(name string) therapistskill.Skill { return therapistskill.Skill(name) }

// demoLimits are made up, for trying the application. A real clinic decides its own.
var demoLimits = map[string]int{
	"training_systolic_min": 90, "training_systolic_max": 160, "training_diastolic_max": 100,
	"training_pulse_min": 50, "training_pulse_max": 110,
}

// settings saves the numbers that booking and training need, unless somebody chose others.
func (s *seeder) settings() error {
	for _, key := range append([]string{
		"slot_minutes", "slot_capacity", "follow_up_tolerance_days", "follow_up_plan_alert_days", "late_change_hours",
		"missed_sessions_limit",
	}, slices.Sorted(maps.Keys(demoLimits))...) {
		saved, err := settings.Latest(s.ctx, s.db, key)
		if err != nil {
			return err
		}
		if saved != nil {
			continue
		}
		definition, _ := settings.Find(key)
		number := definition.Preset
		if limit, ok := demoLimits[key]; ok {
			number = limit
		}
		value, err := json.Marshal(number)
		if err != nil {
			return err
		}
		err = s.db.ClinicSetting.Create().SetKey(key).SetVersionNo(1).SetValue(value).
			SetChangedBy(s.accounts["truongkhoa@example.test"]).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

var demoPatients = []struct {
	first, last, born string
	sex               patient.BiologicalSex
	// treatment is whom they have: a doctor and a therapist, a doctor while the order waits for a therapist, or nobody yet.
	doctor, therapist string
}{
	{"Hòa", "Trần", "1958-04-12", "male", "bacsi1@example.test", "ktv1@example.test"},
	{"Lan", "Nguyễn", "1963-09-02", "female", "bacsi1@example.test", "ktv1@example.test"},
	{"Phúc", "Trịnh", "1955-11-23", "male", "bacsi1@example.test", "ktv2@example.test"},
	{"Mai", "Phạm", "1970-02-15", "female", "bacsi1@example.test", ""},
	{"Nga", "Cao", "1966-07-30", "female", "bacsi2@example.test", "ktv1@example.test"},
	{"Tài", "Phan", "1961-01-19", "male", "bacsi2@example.test", "ktv2@example.test"},
	{"Hạnh", "Đỗ", "1959-12-05", "female", "bacsi2@example.test", "ktv2@example.test"},
	{"Sơn", "Hoàng", "1973-05-27", "male", "bacsi2@example.test", ""},
	{"Thu", "Bùi", "1968-08-08", "female", "", ""},
}

func (s *seeder) patients() error {
	desk := s.accounts["letan@example.test"]
	for i, who := range demoPatients {
		create := s.db.Patient.Create().SetFirstName(who.first).SetLastName(who.last).SetDateOfBirth(care.ParseDay(who.born)).
			SetBiologicalSex(who.sex).SetPhone(fmt.Sprintf("09000001%02d", i+1)).SetCreatedBy(desk)
		if i == 0 {
			create.SetAccountID(s.accounts[patientEmail]).SetAppAgreedAt(s.now)
		}
		p, err := create.Save(s.ctx)
		if err != nil {
			return err
		}
		if who.doctor == "" {
			continue
		}
		doctor, admitted := s.accounts[who.doctor], s.now.AddDate(0, 0, -20-i)
		episode, err := s.db.TreatmentEpisode.Create().SetPatientID(p.ID).SetConditionCode("I63").SetAdmittedAt(admitted).Save(s.ctx)
		if err != nil {
			return err
		}
		err = s.db.Assignment.Create().SetEpisodeID(episode.ID).SetDoctorID(doctor).SetStartedAt(admitted).SetCreatedBy(desk).Exec(s.ctx)
		if err != nil {
			return err
		}
		order := s.db.TherapyOrder.Create().SetEpisodeID(episode.ID).SetDoctorID(doctor).SetKind(therapyorder.KindTherapy).
			SetSkill(therapyorder.SkillPhysical).SetSessionCount(10)
		if who.therapist == "" {
			if err := order.SetCreatedAt(s.now.AddDate(0, 0, -1)).Exec(s.ctx); err != nil {
				return err
			}
			continue
		}
		skilled, err := s.db.TherapistSkill.Query().Where(therapistskill.TherapistIDEQ(s.accounts[who.therapist])).First(s.ctx)
		if err != nil {
			return err
		}
		made, err := order.SetSkill(therapyorder.Skill(skilled.Skill)).SetStatus(therapyorder.StatusAssigned).SetCreatedAt(admitted).Save(s.ctx)
		if err != nil {
			return err
		}
		err = s.db.Assignment.Create().SetEpisodeID(episode.ID).SetTherapistID(s.accounts[who.therapist]).
			SetSkill(assignment.Skill(skilled.Skill)).SetOrderID(made.ID).SetStartedAt(admitted).SetCreatedBy(desk).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) inTreatment() ([]*ent.TreatmentEpisode, error) {
	return s.db.TreatmentEpisode.Query().Where(
		treatmentepisode.HasPatientWith(patient.CreatedByEQ(s.accounts["letan@example.test"])),
		treatmentepisode.HasAssignmentsWith(assignment.DoctorIDIn(s.accounts["bacsi1@example.test"], s.accounts["bacsi2@example.test"])),
	).WithAssignments(func(q *ent.AssignmentQuery) { q.Where(assignment.DoctorIDNotNil()) }).
		Order(ent.Asc(treatmentepisode.FieldID)).All(s.ctx)
}

// examinations gives everybody in treatment a first one, unless a doctor recorded it already.
func (s *seeder) examinations() error {
	episodes, err := s.inTreatment()
	if err != nil {
		return err
	}
	sides := []clinicalrecord.AffectedSide{"left", "right"}
	stages := []stageassessment.ClinicalStage{"spastic", "flaccid", "integration"}
	for i, episode := range episodes {
		isExamined, err := s.db.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(episode.ID)).Exist(s.ctx)
		if err != nil {
			return err
		}
		if isExamined {
			continue
		}
		doctor, at := *episode.Edges.Assignments[0].DoctorID, episode.AdmittedAt
		record, err := s.db.ClinicalRecord.Create().SetEpisodeID(episode.ID).SetVersionNo(1).SetDiagnosis("Nhồi máu não").
			SetIsStroke(true).SetStrokeType(clinicalrecord.StrokeTypeIschemic).SetAffectedSide(sides[i%2]).
			SetOnsetAt(at.AddDate(0, 0, -30)).SetIsOutpatientFit(true).SetOutpatientFitReason("Sinh hiệu ổn định, có người nhà hỗ trợ").
			SetComorbidities([]string{"Tăng huyết áp"}).SetCurrentMedicines([]string{"Aspirin 81 mg"}).
			SetDischargePaperIssuer("Bệnh viện mẫu").SetDischargePaperDate(care.DateOf(at.AddDate(0, 0, -5))).
			SetCreatedBy(doctor).SetRecordedAt(at).Save(s.ctx)
		if err != nil {
			return err
		}
		stage := stages[i%3]
		err = s.db.StageAssessment.Create().SetEpisodeID(episode.ID).SetClinicalRecordID(record.ID).SetNihss(4 + i).SetMrs(3).
			SetBarthel(40 + 5*i).SetTimeStage(stageassessment.TimeStageEarlyRecovery).
			SetTimeStageSource(stageassessment.TimeStageSourceAuto).SetClinicalStage(stage).
			SetClinicalStageStatus(stageassessment.ClinicalStageStatusConfirmed).SetClinicalStageNote("Đánh giá trương lực cơ khi khám").
			SetConfirmedBy(doctor).SetCreatedBy(doctor).
			SetRecordedAt(at).Exec(s.ctx)
		if err != nil {
			return err
		}
		answers := []struct{ factor, answer string }{
			{"can_sit", "yes"}, {"keeps_balance", yesIf(stage != "flaccid")}, {"can_stand", yesIf(stage != "flaccid")},
			{"follows_commands", "yes"}, {"arms_bear_weight", yesIf(stage == "integration")},
			{"orthostatic_hypotension", yesIf(i == 1)}, {"unstable_heart_disease", "no"}, {"unhealed_fracture", "no"},
		}
		err = s.db.ClinicalFinding.MapCreateBulk(answers, func(create *ent.ClinicalFindingCreate, n int) {
			create.SetClinicalRecordID(record.ID).SetFactorCode(answers[n].factor).SetValue(answers[n].answer).
				SetExaminedOn(care.DateOf(at))
		}).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) goals() error {
	episodes, err := s.inTreatment()
	if err != nil {
		return err
	}
	for _, episode := range episodes {
		hasGoals, err := s.db.TreatmentGoals.Query().Where(treatmentgoals.EpisodeIDEQ(episode.ID)).Exist(s.ctx)
		if err != nil {
			return err
		}
		if hasGoals {
			continue
		}
		goal := schema.TreatmentGoal{
			ID: uuid.New(), Activity: "Đi 50 mét trong nhà", Measure: "Không cần người đỡ",
			ReviewOn: care.DateOf(s.now).AddDate(0, 0, 30).Format(time.DateOnly),
		}
		err = s.db.TreatmentGoals.Create().SetEpisodeID(episode.ID).SetVersionNo(1).SetStatus(treatmentgoals.StatusConfirmed).
			SetPatientWish("Muốn tự đi lại trong nhà").SetGoals([]schema.TreatmentGoal{goal}).
			SetCreatedBy(*episode.Edges.Assignments[0].DoctorID).SetRecordedAt(episode.AdmittedAt).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

// roadmaps approves the exercises, and gives whoever has a therapist two of them that they agreed to.
func (s *seeder) roadmaps() error {
	err := s.db.Technique.Update().Where(technique.ReviewedAtIsNil()).SetIsActive(true).SetReviewedAt(s.now).
		SetReviewedBy(s.accounts["truongkhoa@example.test"]).Exec(s.ctx)
	if err != nil {
		return err
	}
	therapists := []int64{s.accounts["ktv1@example.test"], s.accounts["ktv2@example.test"]}
	episodes, err := s.db.TreatmentEpisode.Query().Where(
		treatmentepisode.HasPatientWith(patient.CreatedByEQ(s.accounts["letan@example.test"])),
		treatmentepisode.HasAssignmentsWith(assignment.TherapistIDIn(therapists...)),
	).Order(ent.Asc(treatmentepisode.FieldID)).WithPatient().All(s.ctx)
	if err != nil {
		return err
	}
	exercises, err := s.db.Technique.Query().Where(technique.CodeIn("34", "35")).Order(ent.Asc(technique.FieldCode)).All(s.ctx)
	if err != nil {
		return err
	}
	for _, episode := range episodes {
		hasOne, err := s.db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(episode.ID)).Exist(s.ctx)
		if err != nil {
			return err
		}
		if hasOne {
			continue
		}
		doctor, err := care.MainDoctorID(s.ctx, s.db, episode.ID)
		if err != nil {
			return err
		}
		examination, err := care.LatestExamination(s.ctx, s.db, episode.ID)
		if err != nil {
			return err
		}
		if doctor == 0 || examination == nil {
			continue
		}
		version, err := s.db.RoadmapVersion.Create().SetEpisodeID(episode.ID).SetVersionNo(1).SetClinicalRecordID(examination.ID).
			SetStatus(roadmapversion.StatusApproved).SetCreatedBy(doctor).SetApprovedBy(doctor).SetApprovedAt(s.now).
			SetCreatedAt(s.now).Save(s.ctx)
		if err != nil {
			return err
		}
		err = s.db.RoadmapItem.MapCreateBulk(exercises, func(create *ent.RoadmapItemCreate, i int) {
			create.SetRoadmapVersionID(version.ID).SetTechniqueID(exercises[i].ID).SetTitle(exercises[i].Name).SetPosition(i + 1).
				SetFitGroup(roadmapitem.FitGroupSuitable).SetDose("3 lượt, mỗi lượt 10 lần").SetFrequency("Nghỉ 1 phút giữa các lượt").
				SetStopSigns("Chóng mặt, đau tăng").SetIsHome(true).SetHomeDays([]int{1, 2, 3, 4, 5, 6, 7}).SetHomeTimesPerDay(2).
				SetHomeSupport("Người nhà đứng bên cạnh").SetHomeStopWhen("Chóng mặt hoặc mệt nhiều")
		}).Exec(s.ctx)
		if err != nil {
			return err
		}
		err = s.db.TreatmentConsent.Create().SetEpisodeID(episode.ID).SetRoadmapVersionID(version.ID).SetExplainedBy(doctor).
			SetDeciderKind(treatmentconsent.DeciderKindPatient).SetDeciderName(care.PatientName(episode.Edges.Patient)).
			SetDecision(treatmentconsent.DecisionAgreed).SetMethod(treatmentconsent.MethodPaper).SetDecidedAt(s.now).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

func yesIf(is bool) string {
	if is {
		return "yes"
	}
	return "no"
}

// hours are the clinic's mornings and afternoons, in minutes after midnight.
var hours = map[string][2]int{"morning": {7*60 + 30, 11*60 + 30}, "afternoon": {13*60 + 30, 17 * 60}}

var demoShifts = []struct{ email, part string }{
	{"bacsi1@example.test", "morning"}, {"bacsi2@example.test", "afternoon"},
	{"ktv1@example.test", "morning"}, {"ktv1@example.test", "afternoon"}, {"ktv2@example.test", "morning"},
}

// calendar fills each day from this Monday to the end of next week that has no shift of the made-up staff yet.
func (s *seeder) calendar() error {
	monday := care.MondayOf(care.DateOf(s.now))
	for n := range 14 {
		day := monday.AddDate(0, 0, n)
		for _, who := range demoShifts {
			from := care.StartOf(day).Add(time.Duration(hours[who.part][0]) * time.Minute)
			to := care.StartOf(day).Add(time.Duration(hours[who.part][1]) * time.Minute)
			hasShift, err := s.db.Shift.Query().Where(
				shift.AccountIDEQ(s.accounts[who.email]), shift.StartsAtLT(to), shift.EndsAtGT(from),
			).Exist(s.ctx)
			if err != nil {
				return err
			}
			if hasShift {
				continue
			}
			made, err := s.db.Shift.Create().SetAccountID(s.accounts[who.email]).SetStartsAt(from).SetEndsAt(to).SetSlotMinutes(30).
				SetPlaces(1).SetCreatedBy(s.accounts["truongkhoa@example.test"]).Save(s.ctx)
			if err != nil {
				return err
			}
			if err := s.book(made, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// book gives the shift's owner two or three of their patients, not at the same times every day.
func (s *seeder) book(sh *ent.Shift, n int) error {
	theirs, err := s.db.Assignment.Query().Where(
		assignment.EndedAtIsNil(), assignment.Or(assignment.DoctorIDEQ(sh.AccountID), assignment.TherapistIDEQ(sh.AccountID)),
		assignment.HasEpisodeWith(treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)),
	).Order(ent.Asc(assignment.FieldID)).WithEpisode().All(s.ctx)
	if err != nil {
		return err
	}
	desk := s.accounts["letan@example.test"]
	for i := range min(2+n%2, len(theirs)) {
		a := theirs[(i+n)%len(theirs)]
		// Doctors and therapists take turns, so nobody is in two places.
		slot := i*2 + n%2
		if a.DoctorID == nil {
			slot = i*2 + 1 - n%2
		}
		from := sh.StartsAt.Add(time.Duration(slot) * 30 * time.Minute)
		to := from.Add(30 * time.Minute)
		isOver, isNow, wasMissed := to.Before(s.now), !to.Before(s.now) && !from.After(s.now), (n+i)%5 == 4
		if a.DoctorID != nil {
			status := visit.StatusBooked
			switch {
			case isOver && wasMissed:
				status = visit.StatusMissed
			case isOver:
				status = visit.StatusCompleted
			case isNow:
				status = visit.StatusCheckedIn
			}
			day := care.DateOf(from)
			create := s.db.Visit.Create().SetPatientID(a.Edges.Episode.PatientID).
				SetEpisodeID(a.EpisodeID).SetDoctorID(sh.AccountID).SetKind(visit.KindFollowUp).SetStatus(status).SetShiftID(sh.ID).
				SetStartsAt(from).SetEndsAt(to).SetDueFrom(day).SetDueUntil(day).SetToleranceDays(3).SetCreatedBy(desk)
			if status == visit.StatusCompleted || status == visit.StatusCheckedIn {
				create.SetCheckedInAt(from)
			}
			if err := create.Exec(s.ctx); err != nil {
				return err
			}
			continue
		}
		status := therapysession.StatusBooked
		switch {
		case isOver && wasMissed:
			status = therapysession.StatusMissed
		case isOver:
			status = therapysession.StatusRecorded
		case isNow:
			status = therapysession.StatusCheckedIn
		}
		err := s.db.TherapySession.Create().SetEpisodeID(a.EpisodeID).SetOrderID(*a.OrderID).SetTherapistID(sh.AccountID).
			SetStatus(status).SetShiftID(sh.ID).SetStartsAt(from).SetEndsAt(to).SetCreatedBy(desk).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}
