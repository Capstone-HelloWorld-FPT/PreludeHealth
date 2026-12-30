package api_test

import (
	"testing"

	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/therapistskill"
)

func TestAnExaminationIsUnseenUntilTheAccountOpensIt(t *testing.T) {
	a := newApp(t)
	p := a.treat()
	therapist := a.therapist(therapistskill.SkillPhysical)
	p.assign(therapist, assignment.SkillPhysical)
	newest := a.post(p.doctor, p.path("/examinations"), p.examination(nil)).want(201).id("examination.id")
	view := "/api/examinations/" + newest.String() + "/view"

	list := a.get(p.doctor, p.path("/examinations")).want(200).is("examinations.0.is_unseen", true)
	a.check(list.get("examinations").([]any)[1].(map[string]any)["is_unseen"] == nil, "one from before is marked")
	a.put(p.doctor, view, nil).want(204)
	a.get(p.doctor, p.path("/examinations")).want(200).is("examinations.0.is_unseen", nil)
	a.get(therapist, p.path("/examinations")).want(200).is("examinations.0.is_unseen", true)

	a.put(p.account, view, nil).want(403)
	a.put(a.person(), view, nil).want(403)
}
