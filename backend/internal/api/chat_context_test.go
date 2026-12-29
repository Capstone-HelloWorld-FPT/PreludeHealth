package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/internal/platform/care"
)

func (t *treated) chatContext(who person) response {
	t.Helper()
	return t.get(who, "/api/patients/"+t.patient.ID.String()+"/chat-context")
}

func (t *treated) agreesToAsk() {
	if t.fakes.Purposes == nil {
		t.fakes.Purposes = map[uuid.UUID][]care.Purpose{}
	}
	t.fakes.Purposes[t.patient.ID] = []care.Purpose{care.ChatPurpose, care.SharingPurpose}
}

func TestARelativeGetsOnlyTheGroupsSharedWithThemAtThatMoment(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	patient.agreesToAsk()
	patient.approved(a.technique("Tập ngồi"))
	relative := a.person()
	a.fakes.link(relative.id, patient.patient.ID, care.AskAIGroup, care.RoadmapGroup)

	patient.chatContext(relative).want(200).is("record", nil).is("progress", nil).is("schedule", nil).
		is("roadmap.exercises.0.name", "Tập ngồi")
	a.check(a.logged("chat.context_read") == 1, "the access was not logged")

	a.fakes.Links = nil
	a.fakes.link(relative.id, patient.patient.ID, care.AskAIGroup)
	patient.chatContext(relative).want(200).is("roadmap", nil)

	a.fakes.Links = nil
	a.fakes.link(relative.id, patient.patient.ID, care.RoadmapGroup)
	patient.chatContext(relative).want(403)
	a.fakes.Links = nil
	patient.chatContext(relative).want(403)
	a.check(a.logged("access.denied") == 2, "the refusals were not logged")
}

func TestTheDeIdentifiedDataNamesNobodyAndHoldsNoFreeText(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	patient.agreesToAsk()
	technique := a.technique("Tập ngồi")
	version := patient.approved(technique)

	born := a.clinic.Today().AddDate(-61, 0, 0)
	a.db.Patient.UpdateOne(patient.patient).SetFirstName("Quyến").SetMiddleName("Thị Ngọc").SetLastName("Đoàn").
		SetPhone("0912345678").SetContactName("Phạm Văn Khải").SetDateOfBirth(born).ExecX(ctx)
	a.db.ClinicalRecord.Update().SetDiagnosis("Liệt nửa người do nhồi máu").SetMedicalHistory("Tăng huyết áp lâu năm").
		SetComorbidities([]string{"Đái tháo đường"}).SetCurrentMedicines([]string{"Amlodipin"}).ExecX(ctx)
	a.db.RoadmapItem.UpdateOne(patient.item(version, technique)).SetDose("ba hiệp mỗi sáng").
		SetFrequency("cách ngày").SetStopSigns("chóng mặt").SetSafetyNote("cần người đỡ").SetIsHome(true).
		SetHomeDays([]int{1, 3}).SetHomeTimesPerDay(2).SetHomeSupport("con gái đỡ").SetHomeStopWhen("thấy mệt").ExecX(ctx)
	a.db.StageAssessment.Update().SetBarthel(60).SetFim(80).SetOverrideReason("lý do riêng của bác sĩ").
		SetClinicalStageNote("ghi chú riêng").ExecX(ctx)

	shared := patient.chatContext(patient.account).want(200)
	shared.is("progress.barthel", 60).is("record.clinical_stage", "spastic").is("record.affected_side", "left").
		is("roadmap.exercises.0.days_per_week", 2)

	text := shared.Body.String()
	for _, secret := range []string{
		"Quyến", "Thị Ngọc", "Đoàn", "0912345678", "Phạm Văn Khải", born.Format("2006-01-02"),
		patient.patient.ID.String(), patient.episode.String(), a.db.Account.GetX(ctx, patient.account.id).Email,
		"Liệt nửa người", "Tăng huyết áp", "Đái tháo đường", "Amlodipin", "ba hiệp", "cách ngày", "chóng mặt",
		"cần người đỡ", "con gái đỡ", "thấy mệt", "lý do riêng", "ghi chú riêng",
	} {
		if strings.Contains(text, secret) {
			t.Errorf("the data holds %q: %s", secret, text)
		}
	}
}

func TestTheDeIdentifiedDataNeedsALogAndShowsOnlyWhatIsApproved(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	patient.agreesToAsk()
	patient.approved(a.technique("Tập ngồi"))
	unapproved := a.technique("Tập đứng")
	a.group(care.FitSuitable, unapproved)
	patient.draft(unapproved)

	patient.chatContext(patient.account).want(200).has("roadmap.exercises", 1)
	patient.chatContext(patient.doctor).want(403)

	a.breakLog()
	reply := patient.chatContext(patient.account)
	a.check(reply.Code >= 500 && !strings.Contains(reply.Body.String(), "Tập ngồi"), "data left without a log entry")
}
