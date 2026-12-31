package staffing

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

type PracticeExport struct {
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Body         []byte
}

var exportHeader = []string{
	"Họ tên", "Chức danh", "Loại", "Số giấy phép hành nghề", "Phạm vi hành nghề", "Hành nghề từ", "Giấy phép hết hạn",
	"Giờ hành nghề tại phòng khám", "Nơi làm khác", "Giờ làm ở nơi khác", "Phiên bản", "Ngày hoàn tất đăng ký",
}

var skillTitles = map[therapistskill.Skill]string{
	therapistskill.SkillPhysical: "KTV vật lý trị liệu", therapistskill.SkillOccupational: "KTV hoạt động trị liệu",
	therapistskill.SkillSpeech: "KTV ngôn ngữ trị liệu",
}

var employmentTitles = map[practiceregistration.Employment]string{
	practiceregistration.EmploymentPermanent: "Cơ hữu", practiceregistration.EmploymentCollaborator: "Cộng tác",
}

// plainCell keeps a spreadsheet from running what somebody typed as a formula.
func plainCell(text string) string {
	if strings.ContainsAny(text[:min(1, len(text))], "=+-@\t\r") {
		return "'" + text
	}
	return text
}

func hoursAt(r *ent.PracticeRegistration, place string) string {
	var lines []string
	for _, h := range r.Hours {
		if h.Place == place {
			lines = append(lines, weekdays[h.Weekday]+" "+h.StartsAt+"-"+h.EndsAt)
		}
	}
	return strings.Join(lines, "; ")
}

func exportDay(day *time.Time) string {
	if day == nil {
		return ""
	}
	return day.Format("02/01/2006")
}

// exportPractice is the list for the health authority: every doctor and therapist who works here, with their newest version.
func (f *Feature) exportPractice(ctx context.Context, acc *ent.Account, _ *struct{}) (*PracticeExport, error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	titles := map[int64][]string{}
	doctors, err := f.DB.Doctor.Query().Where(doctor.HasAccountWith(care.WorksHere())).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range doctors {
		titles[d.AccountID] = append(titles[d.AccountID], "Bác sĩ")
	}
	skills, err := f.DB.TherapistSkill.Query().Where(therapistskill.HasTherapistWith(care.WorksHere())).
		Order(ent.Asc(therapistskill.FieldSkill)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range skills {
		titles[s.TherapistID] = append(titles[s.TherapistID], skillTitles[s.Skill])
	}
	ids := make([]int64, 0, len(titles))
	for id := range titles {
		ids = append(ids, id)
	}
	people, err := f.DB.Account.Query().Where(account.IDIn(ids...)).Order(ent.Asc(account.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	versions, err := f.DB.PracticeRegistration.Query().Where(practiceregistration.AccountIDIn(ids...)).
		Order(ent.Asc(practiceregistration.FieldVersionNo)).All(ctx)
	if err != nil {
		return nil, err
	}
	newest := map[int64]*ent.PracticeRegistration{}
	for _, r := range versions {
		newest[r.AccountID] = r
	}

	// Excel reads a CSV as UTF-8 only with this mark.
	out := bytes.NewBufferString("\ufeff")
	sheet := csv.NewWriter(out)
	rows := [][]string{exportHeader}
	for _, who := range people {
		row := []string{care.ToAccountRef(who).FullName, strings.Join(titles[who.ID], ", ")}
		if r := newest[who.ID]; r != nil {
			row = append(row, employmentTitles[r.Employment], r.LicenseNo, r.Scope, exportDay(r.PractisingSince), exportDay(r.LicenseExpiresOn),
				hoursAt(r, "clinic"), care.Or0(r.OtherWorkplace), hoursAt(r, "elsewhere"), strconv.Itoa(r.VersionNo), exportDay(r.CompletedOn))
		} else {
			row = append(row, make([]string, len(exportHeader)-len(row))...)
		}
		for i := range row {
			row[i] = plainCell(row[i])
		}
		rows = append(rows, row)
	}
	if err := sheet.WriteAll(rows); err != nil {
		return nil, err
	}
	if err := audit.By(acc.ID, "practice_registrations.exported").Record(ctx, f.DB); err != nil {
		return nil, err
	}
	return &PracticeExport{ContentType: "text/csv; charset=utf-8", CacheControl: "private, no-store", Body: out.Bytes()}, nil
}
