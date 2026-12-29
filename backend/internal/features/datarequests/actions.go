package datarequests

import (
	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/care"
)

func (v viewer) handles(filed *ent.DataRequest, doctors mainDoctors) bool {
	if isParty(v.account.ID, filed) {
		return false
	}
	switch filed.Handler {
	case datarequest.HandlerReception:
		return v.mayReceive
	case datarequest.HandlerAdmin:
		return v.mayManage
	}
	if v.isSuperAdmin || doctors.include(filed, v.account.ID) {
		return true
	}
	hasMainDoctor := len(withoutParties(filed, doctors[care.Or0(filed.PatientID)])) > 0
	return v.mayAnswerClinical && !hasMainDoctor
}

func (v viewer) mayAcknowledge(filed *ent.DataRequest, doctors mainDoctors) bool {
	return v.handles(filed, doctors) || (v.mayManage && !isParty(v.account.ID, filed))
}

func (v viewer) mayReassign(filed *ent.DataRequest, doctors mainDoctors) bool {
	isFollowerWhoReads := v.mayManage && !isParty(v.account.ID, filed) && v.viewOf(filed, doctors) == viewFull
	return v.handles(filed, doctors) || isFollowerWhoReads
}

func (v viewer) actionsOn(filed *ent.DataRequest, doctors mainDoctors, isExtensible bool) []string {
	actions := []string{}
	if filed.Status == datarequest.StatusAnswered {
		return actions
	}
	isNews := filed.Status == datarequest.StatusReceived || v.viewOf(filed, doctors) == viewFull
	if isNews && v.mayAcknowledge(filed, doctors) {
		actions = append(actions, "acknowledge")
	}
	if v.mayReassign(filed, doctors) {
		actions = append(actions, "reassign")
	}
	if !v.handles(filed, doctors) {
		return actions
	}
	if isExtensible {
		actions = append(actions, "extend")
	}
	actions = append(actions, "answer")
	return actions
}
