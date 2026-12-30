package datarequests

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

type mainDoctors map[uuid.UUID][]int64

func (d mainDoctors) include(filed *ent.DataRequest, accountID int64) bool {
	return slices.Contains(d[care.Or0(filed.PatientID)], accountID)
}

func (f *Feature) mainDoctorsOf(ctx context.Context, db *ent.Client, rows ...*ent.DataRequest) (mainDoctors, error) {
	var patientIDs []uuid.UUID
	for _, filed := range rows {
		if filed.About == datarequest.AboutClinical {
			patientIDs = append(patientIDs, care.Or0(filed.PatientID))
		}
	}
	return f.doctorsOfPatients(ctx, db, patientIDs...)
}

func (f *Feature) doctorsOfPatients(ctx context.Context, db *ent.Client, patientIDs ...uuid.UUID) (mainDoctors, error) {
	doctors := mainDoctors{}
	if len(patientIDs) == 0 {
		return doctors, nil
	}
	approvers, err := f.HolderIDs(ctx, db, rbac.RoadmapsApprove)
	if err != nil {
		return nil, err
	}
	assignments, err := db.Assignment.Query().Where(
		assignment.EndedAtIsNil(), assignment.DoctorIDIn(approvers...),
		assignment.HasEpisodeWith(treatmentepisode.PatientIDIn(patientIDs...)),
	).WithEpisode().All(ctx)
	if err != nil {
		return nil, err
	}
	for _, one := range assignments {
		patientID := one.Edges.Episode.PatientID
		doctors[patientID] = append(doctors[patientID], *one.DoctorID)
	}
	return doctors, nil
}

func isSubjectOf(accountID int64, filed *ent.DataRequest) bool {
	about := filed.Edges.Patient
	isPatient := about != nil && care.Or0(about.AccountID) == accountID
	return isPatient || care.Or0(filed.AccountID) == accountID
}

func isParty(accountID int64, filed *ent.DataRequest) bool {
	return care.Or0(filed.RequesterAccountID) == accountID || isSubjectOf(accountID, filed)
}

func withoutParties(filed *ent.DataRequest, ids []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return isParty(id, filed) })
}

func mainDoctorOf(filed *ent.DataRequest, doctors mainDoctors) *int64 {
	ids := withoutParties(filed, doctors[care.Or0(filed.PatientID)])
	if filed.Handler != datarequest.HandlerMainDoctor || len(ids) == 0 {
		return nil
	}
	return &ids[0]
}

func handlerRole(filed *ent.DataRequest, doctors mainDoctors) string {
	if filed.Handler == datarequest.HandlerMainDoctor && mainDoctorOf(filed, doctors) == nil {
		return "head"
	}
	return string(filed.Handler)
}

func (f *Feature) handlersOf(ctx context.Context, db *ent.Client, filed *ent.DataRequest) ([]int64, error) {
	switch filed.Handler {
	case datarequest.HandlerReception:
		ids, err := f.HolderIDs(ctx, db, rbac.DataRequestsReceive)
		return withoutParties(filed, ids), err
	case datarequest.HandlerAdmin:
		ids, err := f.HolderIDs(ctx, db, rbac.DataRequestsManage)
		return withoutParties(filed, ids), err
	}
	doctors, err := f.mainDoctorsOf(ctx, db, filed)
	if err != nil {
		return nil, err
	}
	ids := withoutParties(filed, doctors[care.Or0(filed.PatientID)])
	if len(ids) > 0 {
		return ids, nil
	}
	ids, err = f.HolderIDs(ctx, db, rbac.DataRequestsClinicalAnswer)
	return withoutParties(filed, ids), err
}

func (f *Feature) tellStaff(ctx context.Context, db *ent.Client, filed *ent.DataRequest, news care.Notice) error {
	handlers, err := f.handlersOf(ctx, db, filed)
	if err != nil {
		return err
	}
	followers, err := f.HolderIDs(ctx, db, rbac.DataRequestsManage)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, news, slices.Concat(handlers, withoutParties(filed, followers))...)
}
