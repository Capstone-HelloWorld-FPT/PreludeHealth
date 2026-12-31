// Command seed fills a local database with a made-up clinic to try the application with: staff, patients, shifts and
// bookings from this week to the end of next week. Running it again adds the days that have come closer since.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/migrate/migrations"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/role"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := requireLocal(cfg); err != nil {
		return err
	}
	password := os.Getenv("DEMO_PASSWORD")
	if len(password) < 8 {
		return errors.New("set DEMO_PASSWORD in .env to at least 8 characters: every made-up account signs in with it")
	}
	client, sqlDB, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := migrations.Up(ctx, sqlDB); err != nil {
		return err
	}
	hash, err := authn.HashPassword(password)
	if err != nil {
		return err
	}
	return db.WithTx(ctx, client, func(tx *ent.Tx) error {
		s := &seeder{ctx: ctx, db: tx.Client(), now: time.Now(), password: hash}
		if err := s.people(); err != nil {
			return err
		}
		if err := s.calendar(); err != nil {
			return err
		}
		for _, who := range staff {
			fmt.Printf("%-28s %s\n", who.email, who.role.label)
		}
		fmt.Printf("%-28s %s\n", patientEmail, "Người bệnh")
		fmt.Println("They all sign in with DEMO_PASSWORD from backend/.env.")
		return nil
	})
}

// requireLocal: made-up people with one shared password must never reach the real clinic.
func requireLocal(cfg config.Config) error {
	target, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	if cfg.IsProduction() || !slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, target.Hostname()) {
		return errors.New("this only runs on a database on this computer")
	}
	return nil
}

type seeder struct {
	ctx      context.Context
	db       *ent.Client
	now      time.Time
	password string
	// By email.
	accounts map[string]int64
}

type demoRole struct {
	name, label string
	may         []rbac.Permission
}

var (
	doctorRole = demoRole{"demo-doctor", "Bác sĩ (mẫu)", []rbac.Permission{
		rbac.RoadmapsView, rbac.RoadmapsApprove, rbac.TherapyOrdersManage, rbac.ProposalsDecide, rbac.VisitsManage,
		rbac.HandoversWrite, rbac.DataBreachesReport, rbac.GuidelinesAsk, rbac.IncidentsReport,
	}}
	therapistRole = demoRole{"demo-therapist", "Kỹ thuật viên (mẫu)", []rbac.Permission{
		rbac.RoadmapsView, rbac.ProposalsSend, rbac.TherapySessionsRecord, rbac.HandoversWrite, rbac.DataBreachesReport, rbac.GuidelinesAsk, rbac.IncidentsReport,
	}}
	receptionRole = demoRole{"demo-reception", "Lễ tân (mẫu)", []rbac.Permission{
		rbac.PatientsView, rbac.PatientsCreate, rbac.PatientsUpdate, rbac.AppointmentsManage, rbac.AppointmentsStaffAssign,
		rbac.TreatmentConsentsRecord, rbac.DataBreachesReport, rbac.ComplaintsReceive, rbac.DataRequestsReceive, rbac.IncidentsReport,
	}}
	headRole = demoRole{"demo-head", "Trưởng khoa (mẫu)", []rbac.Permission{
		rbac.PatientsView, rbac.RoadmapsViewAll, rbac.DoctorChangesDecide, rbac.ClosuresDecide, rbac.TreatmentConsentsDecide, rbac.ClinicShiftsManage,
		rbac.AppointmentsCoversAssign, rbac.ClinicClinicalSettingsManage, rbac.DataBreachesConclude, rbac.GuidelinesAsk,
		rbac.ComplaintsClinicalAnswer, rbac.DataRequestsClinicalAnswer,
		rbac.HeadDelegationsManage, rbac.IncidentsHandle, rbac.OutagesManage,
	}}
	adminRole = demoRole{"demo-admin", "Quản trị (mẫu)", []rbac.Permission{
		rbac.ClinicSettingsManage, rbac.AccountsView, rbac.AccountsUpdate, rbac.AccountsRolesManage, rbac.RolesView,
		rbac.AuditLogsView, rbac.DataBreachesReport, rbac.DataBreachesManage, rbac.ComplaintsManage,
		rbac.DataRequestsManage,
	}}
	secondApproverRole = demoRole{
		"demo-second-approver", "Người duyệt khiếu nại thứ hai (mẫu)",
		append(slices.Clone(doctorRole.may), rbac.ComplaintsHeadAnswer),
	}
)

const patientEmail = "benhnhan@example.test"

var staff = []struct {
	email, first, last string
	role               demoRole
	// maxPatients makes a doctor, and skill a therapist.
	maxPatients int
	skill       string
}{
	{"letan@example.test", "Diệp", "Phạm", receptionRole, 0, ""},
	{"bacsi1@example.test", "Minh", "Nguyễn", doctorRole, 25, ""},
	{"bacsi2@example.test", "Khang", "Vũ", doctorRole, 25, ""},
	{"ktv1@example.test", "Trang", "Đỗ", therapistRole, 0, "physical"},
	{"ktv2@example.test", "Đức", "Hoàng", therapistRole, 0, "occupational"},
	{"truongkhoa@example.test", "Khánh", "Phạm", headRole, 0, ""},
	{"quantri@example.test", "Ngọc", "Lê", adminRole, 0, ""},
	{"bacsi3@example.test", "Vân", "Đặng", secondApproverRole, 25, ""},
}

// registerPractice makes a completed registration, without which nobody gets shifts or patients.
func (s *seeder) registerPractice(id int64) error {
	isRegistered, err := s.db.PracticeRegistration.Query().Where(practiceregistration.AccountIDEQ(id)).Exist(s.ctx)
	if err != nil || isRegistered {
		return err
	}
	var hours []schema.PracticeHours
	for weekday := 1; weekday <= 7; weekday++ {
		hours = append(hours, schema.PracticeHours{Place: "clinic", Weekday: weekday, StartsAt: "07:00", EndsAt: "19:00"})
	}
	since := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)
	return s.db.PracticeRegistration.Create().SetAccountID(id).SetVersionNo(1).
		SetEmployment(practiceregistration.EmploymentPermanent).SetLicenseNo(fmt.Sprintf("DEMO-%d", id)).
		SetScope("Phục hồi chức năng").SetPractisingSince(since).SetHours(hours).SetCompletedOn(since).SetCreatedBy(id).Exec(s.ctx)
}

func (s *seeder) people() error {
	s.accounts = map[string]int64{}
	if err := db.SeedDefaultRole(s.ctx, s.db); err != nil {
		return err
	}
	for _, who := range staff {
		roleID, err := s.role(who.role)
		if err != nil {
			return err
		}
		id, isNew, err := s.account(who.email, who.first, who.last)
		if err != nil {
			return err
		}
		if who.maxPatients > 0 || who.skill != "" {
			if err := s.registerPractice(id); err != nil {
				return err
			}
		}
		if !isNew {
			continue
		}
		if err := s.db.AccountRole.Create().SetAccountID(id).SetRoleID(roleID).Exec(s.ctx); err != nil {
			return err
		}
		if who.maxPatients > 0 {
			err = s.db.Doctor.Create().SetAccountID(id).SetMaxPatients(who.maxPatients).
				SetPractisingSince(time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)).Exec(s.ctx)
		} else if who.skill != "" {
			err = s.db.TherapistSkill.Create().SetTherapistID(id).SetSkill(skillOf(who.skill)).Exec(s.ctx)
		}
		if err != nil {
			return err
		}
	}
	if _, _, err := s.account(patientEmail, "Hòa", "Trần"); err != nil {
		return err
	}
	if err := s.settings(); err != nil {
		return err
	}
	isSeeded, err := s.db.Patient.Query().Where(patient.CreatedByEQ(s.accounts["letan@example.test"])).Exist(s.ctx)
	if err != nil {
		return err
	}
	if !isSeeded {
		if err := s.patients(); err != nil {
			return err
		}
		if err := s.addPatientsWhoDoNotDecide(); err != nil {
			return err
		}
	}
	if err := s.examinations(); err != nil {
		return err
	}
	if err := s.goals(); err != nil {
		return err
	}
	return s.roadmaps()
}

func (s *seeder) role(want demoRole) (int64, error) {
	made, err := s.db.Role.Query().Where(role.NameEQ(want.name)).Only(s.ctx)
	if ent.IsNotFound(err) {
		made, err = s.db.Role.Create().SetName(want.name).SetLabel(want.label).SetWeight(10).Save(s.ctx)
	}
	if err != nil {
		return 0, err
	}
	for _, node := range want.may {
		// An earlier run may have made the role before this permission existed.
		has, err := s.db.PermissionNode.Query().Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeRole),
			permissionnode.SubjectIDEQ(made.ID), permissionnode.NodeEQ(string(node))).Exist(s.ctx)
		if err != nil {
			return 0, err
		}
		if has {
			continue
		}
		err = s.db.PermissionNode.Create().SetSubjectType(permissionnode.SubjectTypeRole).SetSubjectID(made.ID).
			SetNode(string(node)).Exec(s.ctx)
		if err != nil {
			return 0, err
		}
	}
	return made.ID, nil
}

// account also gives an earlier one the password that is in .env now.
func (s *seeder) account(email, first, last string) (int64, bool, error) {
	existing, err := s.db.Account.Query().Where(account.EmailEQ(email)).Only(s.ctx)
	if err == nil {
		s.accounts[email] = existing.ID
		return existing.ID, false, existing.Update().SetPassword(s.password).Exec(s.ctx)
	}
	if !ent.IsNotFound(err) {
		return 0, false, err
	}
	made, err := s.db.Account.Create().SetEmail(email).SetFirstName(first).SetLastName(last).SetPassword(s.password).
		SetEmailVerifiedAt(s.now).SetTermsVersion("1").SetTermsAcceptedAt(s.now).Save(s.ctx)
	if err != nil {
		return 0, false, err
	}
	s.accounts[email] = made.ID
	return made.ID, true, nil
}
