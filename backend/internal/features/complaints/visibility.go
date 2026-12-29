package complaints

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

var staffPermissions = []rbac.Permission{
	rbac.ComplaintsReceive, rbac.ComplaintsManage, rbac.ComplaintsClinicalAnswer, rbac.ComplaintsHeadAnswer,
}

type viewer struct {
	account           *ent.Account
	isSuperAdmin      bool
	mayReceive        bool
	mayManage         bool
	mayAnswerClinical bool
	mayAnswerHead     bool
}

type view int

const (
	viewNone view = iota
	viewReduced
	viewFull
)

func (f *Feature) viewerOf(ctx context.Context, acc *ent.Account) (viewer, error) {
	decisions, err := f.Checker.Decisions(ctx, acc, rbac.Global())
	if err != nil {
		return viewer{}, err
	}
	granted := map[rbac.Permission]bool{}
	for _, decision := range decisions {
		granted[decision.Permission] = decision.Allowed
	}
	return viewer{
		account:           acc,
		isSuperAdmin:      f.Checker.IsSuperAdmin(acc),
		mayReceive:        granted[rbac.ComplaintsReceive],
		mayManage:         granted[rbac.ComplaintsManage],
		mayAnswerClinical: granted[rbac.ComplaintsClinicalAnswer],
		mayAnswerHead:     granted[rbac.ComplaintsHeadAnswer],
	}, nil
}

func (v viewer) isSender(filed *ent.Complaint) bool {
	return care.Or0(filed.SenderAccountID) == v.account.ID
}

func (v viewer) isSubject(filed *ent.Complaint) bool {
	about := filed.Edges.Patient
	return about != nil && care.Or0(about.AccountID) == v.account.ID
}

func (v viewer) isHead() bool { return v.mayAnswerClinical && !v.isSuperAdmin }

func (v viewer) viewOf(filed *ent.Complaint) view {
	switch {
	case v.isSender(filed):
		return viewFull
	case v.isSubject(filed):
		return viewNone
	case v.isSuperAdmin:
		return viewFull
	case filed.IsAboutHead && v.isHead():
		return viewNone
	case v.isResponder(filed):
		return viewFull
	case !v.mayReceive && !v.mayManage:
		return viewNone
	case filed.Category == complaint.CategoryAdministrative && !filed.IsAboutHead:
		return viewFull
	default:
		return viewReduced
	}
}

func (v viewer) isResponder(filed *ent.Complaint) bool {
	if v.isSender(filed) || v.isSubject(filed) {
		return false
	}
	switch {
	case filed.IsAboutHead:
		return v.mayAnswerHead && !v.mayAnswerClinical
	case filed.Category == complaint.CategoryClinical:
		return v.mayAnswerClinical
	default:
		return v.mayManage
	}
}

func (v viewer) recordsLetters(filed *ent.Complaint) bool {
	return v.mayManage && !v.isHead() && !v.isSender(filed) && !v.isSubject(filed)
}

func (v viewer) mayAcknowledge(filed *ent.Complaint, needsLetter bool) bool {
	isReader := !v.isSender(filed) && v.viewOf(filed) == viewFull
	return isReader || (needsLetter && v.recordsLetters(filed))
}

func (v viewer) actionsOn(filed *ent.Complaint, needsLetter bool) []string {
	actions := []string{}
	if filed.Status == complaint.StatusAnswered {
		return actions
	}
	if filed.Status == complaint.StatusReceived && v.mayAcknowledge(filed, needsLetter) {
		actions = append(actions, "acknowledge")
	}
	if v.isResponder(filed) {
		return append(actions, "answer", "reroute", "extend")
	}
	if needsLetter && v.recordsLetters(filed) {
		actions = append(actions, "answer")
	}
	return actions
}

func (v viewer) visible() predicate.Complaint {
	staffSee := []predicate.Complaint{
		complaint.Or(complaint.PatientIDIsNil(), complaint.HasPatientWith(care.NotOwn(v.account.ID))),
	}
	if !v.isSuperAdmin && !v.mayReceive && !v.mayManage {
		var kinds []predicate.Complaint
		if v.mayAnswerClinical {
			kinds = append(kinds, complaint.CategoryEQ(complaint.CategoryClinical))
		}
		if v.mayAnswerHead {
			kinds = append(kinds, complaint.IsAboutHead(true))
		}
		staffSee = append(staffSee, complaint.Or(kinds...))
	}
	if v.isHead() {
		staffSee = append(staffSee, complaint.IsAboutHead(false))
	}
	return complaint.Or(complaint.SenderAccountIDEQ(v.account.ID), complaint.And(staffSee...))
}

func load(ctx context.Context, db *ent.Client, matching predicate.Complaint) (*ent.Complaint, error) {
	return db.Complaint.Query().Where(matching).WithPatient(namedPatient).Only(ctx)
}

func namedPatient(query *ent.PatientQuery) {
	query.Select(patient.FieldID, patient.FieldAccountID, patient.FieldFirstName, patient.FieldMiddleName,
		patient.FieldLastName, patient.FieldDateOfBirth)
}

func (f *Feature) record(ctx context.Context, db *ent.Client, entry audit.Entry, filed *ent.Complaint) error {
	entry.PatientID = filed.PatientID
	entry.OccurredAt = f.Now()
	return entry.On("complaint", filed.ID).Record(ctx, db)
}

func (f *Feature) refuse(ctx context.Context, acc *ent.Account, filed *ent.Complaint) error {
	if err := f.record(ctx, f.DB, audit.By(acc.ID, "access.denied").Denied(), filed); err != nil {
		return err
	}
	return rbac.ErrForbidden
}
