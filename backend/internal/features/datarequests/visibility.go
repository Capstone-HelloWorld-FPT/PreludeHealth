package datarequests

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

var staffPermissions = []rbac.Permission{
	rbac.DataRequestsReceive, rbac.DataRequestsManage, rbac.DataRequestsClinicalAnswer, rbac.RoadmapsApprove,
}

type viewer struct {
	account            *ent.Account
	isSuperAdmin       bool
	mayReceive         bool
	mayManage          bool
	mayAnswerClinical  bool
	mayApproveRoadmaps bool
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
		account:            acc,
		isSuperAdmin:       f.Checker.IsSuperAdmin(acc),
		mayReceive:         granted[rbac.DataRequestsReceive],
		mayManage:          granted[rbac.DataRequestsManage],
		mayAnswerClinical:  granted[rbac.DataRequestsClinicalAnswer],
		mayApproveRoadmaps: granted[rbac.RoadmapsApprove],
	}, nil
}

func (v viewer) isRequester(filed *ent.DataRequest) bool {
	return care.Or0(filed.RequesterAccountID) == v.account.ID
}

func hasRepresentativeLeft(filed *ent.DataRequest) bool {
	named := filed.Edges.Representative
	return named != nil && named.EndedAt != nil
}

func (v viewer) isSubject(filed *ent.DataRequest) bool {
	return isSubjectOf(v.account.ID, filed)
}

func (v viewer) viewOf(filed *ent.DataRequest, doctors mainDoctors) view {
	isClinical := filed.About == datarequest.AboutClinical
	followsEvery := v.mayReceive || v.mayManage
	switch {
	case v.isRequester(filed) && hasRepresentativeLeft(filed):
		return viewReduced
	case v.isRequester(filed):
		return viewFull
	case v.isSubject(filed):
		return viewNone
	case v.isSuperAdmin:
		return viewFull
	case !isClinical && followsEvery:
		return viewFull
	case !isClinical:
		return viewNone
	case v.mayAnswerClinical || doctors.include(filed, v.account.ID):
		return viewFull
	case followsEvery:
		return viewReduced
	default:
		return viewNone
	}
}

func (v viewer) visible() predicate.DataRequest {
	staffSee := []predicate.DataRequest{
		datarequest.Or(datarequest.PatientIDIsNil(), datarequest.HasPatientWith(care.NotOwn(v.account.ID))),
		datarequest.Or(datarequest.AccountIDIsNil(), datarequest.AccountIDNEQ(v.account.ID)),
	}
	if !v.isSuperAdmin && !v.mayReceive && !v.mayManage {
		var clinical []predicate.DataRequest
		if v.mayAnswerClinical {
			clinical = append(clinical, datarequest.AboutEQ(datarequest.AboutClinical))
		}
		if v.mayApproveRoadmaps {
			isMyPatient := patient.HasEpisodesWith(treatmentepisode.HasAssignmentsWith(
				assignment.DoctorIDEQ(v.account.ID), assignment.EndedAtIsNil()))
			clinical = append(clinical, datarequest.And(
				datarequest.AboutEQ(datarequest.AboutClinical), datarequest.HasPatientWith(isMyPatient)))
		}
		staffSee = append(staffSee, datarequest.Or(clinical...))
	}
	return datarequest.Or(datarequest.RequesterAccountIDEQ(v.account.ID), datarequest.And(staffSee...))
}

func load(ctx context.Context, db *ent.Client, matching predicate.DataRequest) (*ent.DataRequest, error) {
	return db.DataRequest.Query().Where(matching).WithPatient(namedPatient).WithAccount().WithRepresentative().
		Only(ctx)
}

func namedPatient(query *ent.PatientQuery) {
	query.Select(patient.FieldID, patient.FieldAccountID, patient.FieldFirstName, patient.FieldMiddleName,
		patient.FieldLastName, patient.FieldDateOfBirth)
}

func (f *Feature) record(ctx context.Context, db *ent.Client, entry audit.Entry, filed *ent.DataRequest) error {
	entry.PatientID = filed.PatientID
	entry.OccurredAt = f.Now()
	return entry.On("data_request", filed.ID).Record(ctx, db)
}

func (f *Feature) refuse(ctx context.Context, acc *ent.Account, filed *ent.DataRequest) error {
	if err := f.record(ctx, f.DB, audit.By(acc.ID, "access.denied").Denied(), filed); err != nil {
		return err
	}
	return rbac.ErrForbidden
}
