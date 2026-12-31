package downtime

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/alert"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/settings"
)

type booking struct {
	at      time.Time
	patient uuid.UUID
	what    string
	staff   []int64
}

// bookings are the visits and sessions of one day, in clinic time.
func (f *Feature) bookings(ctx context.Context, day time.Time) ([]booking, error) {
	from, to := care.StartOf(day), care.StartOf(day.AddDate(0, 0, 1))
	visits, err := f.DB.Visit.Query().Where(visit.StatusIn(visit.StatusBooked, visit.StatusCheckedIn),
		visit.StartsAtGTE(from), visit.StartsAtLT(to)).All(ctx)
	if err != nil {
		return nil, err
	}
	sessions, err := f.DB.TherapySession.Query().Where(
		therapysession.StatusIn(therapysession.StatusBooked, therapysession.StatusCheckedIn),
		therapysession.StartsAtGTE(from), therapysession.StartsAtLT(to)).WithEpisode().All(ctx)
	if err != nil {
		return nil, err
	}
	var out []booking
	for _, v := range visits {
		staff := []int64{v.DoctorID}
		if v.CoveringDoctorID != nil {
			staff = append(staff, *v.CoveringDoctorID)
		}
		out = append(out, booking{*v.StartsAt, v.PatientID, "Khám", staff})
	}
	for _, s := range sessions {
		staff := []int64{s.TherapistID}
		if s.CoveringTherapistID != nil {
			staff = append(staff, *s.CoveringTherapistID)
		}
		out = append(out, booking{s.StartsAt, s.Edges.Episode.PatientID, "Tập", staff})
	}
	slices.SortStableFunc(out, func(a, b booking) int { return a.at.Compare(b.at) })
	return out, nil
}

func orNone(text *string) string {
	if text == nil || *text == "" {
		return "không có"
	}
	return *text
}

// receptionText has times, names, phone numbers and who sees them, and nothing medical.
func (f *Feature) receptionText(ctx context.Context, day time.Time) (string, []string, error) {
	rows, err := f.bookings(ctx, day)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "LỊCH HẸN NGÀY %s\n\n", day.Format("02/01/2006"))
	patients := []string{}
	for _, row := range rows {
		p, err := f.DB.Patient.Get(ctx, row.patient)
		if err != nil {
			return "", nil, err
		}
		names := make([]string, 0, len(row.staff))
		for _, id := range row.staff {
			account, err := f.DB.Account.Get(ctx, id)
			if err != nil {
				return "", nil, err
			}
			names = append(names, care.AccountName(account))
		}
		fmt.Fprintf(&b, "%s  %s  %s, SĐT %s, với %s\n", care.InClinicTime(row.at).Format("15:04"), row.what,
			care.PatientName(p), orNone(p.Phone), strings.Join(names, ", "))
		patients = append(patients, p.ID.String())
	}
	slices.Sort(patients)
	return b.String(), slices.Compact(patients), nil
}

// clinicalText is about the patients the account is responsible for, or covers that day.
func (f *Feature) clinicalText(ctx context.Context, accountID int64, day time.Time) (string, []string, error) {
	held, err := f.DB.Assignment.Query().Where(assignment.EndedAtIsNil(),
		assignment.Or(assignment.DoctorIDEQ(accountID), assignment.TherapistIDEQ(accountID))).WithEpisode().All(ctx)
	if err != nil {
		return "", nil, err
	}
	ids := []uuid.UUID{}
	for _, a := range held {
		if a.Edges.Episode.Status == treatmentepisode.StatusAdmitted {
			ids = append(ids, a.Edges.Episode.PatientID)
		}
	}
	rows, err := f.bookings(ctx, day)
	if err != nil {
		return "", nil, err
	}
	for _, row := range rows {
		if slices.Contains(row.staff, accountID) {
			ids = append(ids, row.patient)
		}
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	ids = slices.Compact(ids)

	var b strings.Builder
	fmt.Fprintf(&b, "HỒ SƠ DỰ PHÒNG NGÀY %s\n", day.Format("02/01/2006"))
	if err := f.writeThresholds(ctx, &b); err != nil {
		return "", nil, err
	}
	patients := []string{}
	for _, id := range ids {
		if err := f.writePatient(ctx, &b, id); err != nil {
			return "", nil, err
		}
		patients = append(patients, id.String())
	}
	return b.String(), patients, nil
}

func (f *Feature) writeThresholds(ctx context.Context, b *strings.Builder) error {
	b.WriteString("Ngưỡng trước khi tập:")
	for _, limit := range []struct{ key, label string }{
		{"training_systolic_min", "tâm thu từ"}, {"training_systolic_max", "đến"}, {"training_diastolic_max", "tâm trương tối đa"},
		{"training_pulse_min", "mạch từ"}, {"training_pulse_max", "đến"},
	} {
		value, isSet, err := settings.NumberIfSet(ctx, f.DB, limit.key)
		if err != nil {
			return err
		}
		if isSet {
			fmt.Fprintf(b, " %s %d", limit.label, value)
		} else {
			fmt.Fprintf(b, " %s (chưa cấu hình)", limit.label)
		}
	}
	b.WriteString("\n")
	return nil
}

func (f *Feature) writePatient(ctx context.Context, b *strings.Builder, patientID uuid.UUID) error {
	p, err := f.DB.Patient.Get(ctx, patientID)
	if err != nil {
		return err
	}
	born := "chưa rõ"
	if p.DateOfBirth != nil {
		born = p.DateOfBirth.Format("02/01/2006")
	}
	fmt.Fprintf(b, "\n=== %s, sinh %s\n", care.PatientName(p), born)
	episode, err := f.DB.TreatmentEpisode.Query().Where(treatmentepisode.PatientIDEQ(patientID),
		treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted)).First(ctx)
	if ent.IsNotFound(err) {
		b.WriteString("Chưa có đợt điều trị.\n")
		return nil
	}
	if err != nil {
		return err
	}
	record, err := f.DB.ClinicalRecord.Query().Where(clinicalrecord.EpisodeIDEQ(episode.ID)).
		Order(ent.Desc(clinicalrecord.FieldVersionNo)).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if record != nil {
		fmt.Fprintf(b, "Chẩn đoán: %s\n", record.Diagnosis)
	}
	orders, err := f.DB.TherapyOrder.Query().Where(therapyorder.EpisodeIDEQ(episode.ID),
		therapyorder.StatusIn(therapyorder.StatusWaiting, therapyorder.StatusAssigned)).All(ctx)
	if err != nil {
		return err
	}
	for _, o := range orders {
		count := ""
		if o.SessionCount != nil {
			count = fmt.Sprintf(", %d buổi", *o.SessionCount)
		}
		fmt.Fprintf(b, "Chỉ định: %s%s\n", o.Kind, count)
	}
	if err := f.writeRoadmap(ctx, b, episode.ID, patientID); err != nil {
		return err
	}
	alerts, err := f.DB.Alert.Query().Where(alert.EpisodeIDEQ(episode.ID), alert.ClosedAtIsNil()).All(ctx)
	if err != nil {
		return err
	}
	for _, a := range alerts {
		fmt.Fprintf(b, "CẢNH BÁO đang mở (%s): %s\n", a.Level, strings.Join(a.Symptoms, ", "))
	}
	return nil
}

func (f *Feature) writeRoadmap(ctx context.Context, b *strings.Builder, episodeID, patientID uuid.UUID) error {
	version, err := f.DB.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(episodeID),
		roadmapversion.StatusEQ(roadmapversion.StatusApproved)).First(ctx)
	if ent.IsNotFound(err) {
		b.WriteString("Chưa có lộ trình được duyệt.\n")
		return nil
	}
	if err != nil {
		return err
	}
	if version.PausedAt != nil {
		fmt.Fprintf(b, "LỘ TRÌNH ĐANG TẠM DỪNG: %s\n", orNone(version.PauseReason))
	}
	consent, err := care.LatestConsent(ctx, f.DB, version)
	if err != nil {
		return err
	}
	agreed := "CHƯA có"
	if consent != nil && consent.Decision == "agreed" {
		agreed = "có"
	}
	fmt.Fprintf(b, "Đồng ý điều trị: %s\n", agreed)
	items, err := f.DB.RoadmapItem.Query().Where(roadmapitem.RoadmapVersionIDEQ(version.ID)).
		Order(ent.Asc(roadmapitem.FieldPosition)).All(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		locked, err := f.DB.ExerciseLock.Query().Where(exerciselock.PatientIDEQ(patientID), exerciselock.RoadmapItemIDEQ(item.ID),
			exerciselock.UnlockedAtIsNil()).Exist(ctx)
		if err != nil {
			return err
		}
		mark := ""
		if locked {
			mark = " [ĐANG KHÓA]"
		}
		dose := ""
		if item.Dose != nil {
			dose = ": " + *item.Dose
		}
		fmt.Fprintf(b, "- %s%s%s\n", item.Title, dose, mark)
	}
	return nil
}
