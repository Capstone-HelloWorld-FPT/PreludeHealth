package exercises

import (
	"cmp"
	"slices"

	"preludehealth/backend/internal/platform/care"
)

// rule says when an exercise fits. A lock rules it out, notYet means the patient isn't there yet, and a caution needs
// the doctor's note.
type rule struct {
	code                    string
	locks, notYet, cautions []condition
}

var (
	fracture        = answered("unhealed_fracture", "yes", "Có gãy xương chưa liền")
	pressureDrops   = answered("orthostatic_hypotension", "yes", "Huyết áp tụt khi đứng")
	weakArms        = armsBearNoWeight("Cả hai tay không chịu được lực")
	cannotSit       = answered("can_sit", "no", "Chưa tự ngồi được")
	losesBalance    = answered("keeps_balance", "no", "Chưa giữ được thăng bằng")
	unstableHeart   = answered("unstable_heart_disease", "yes", "Bệnh tim mạch chưa ổn định")
	followsNoOrders = answered("follows_commands", "no", "Chưa làm theo được yêu cầu")
	flaccid         = inFlaccidStage("Vẫn còn ở giai đoạn liệt mềm")
)

// rules follow Bộ Y tế's decision 3553/QĐ-BYT, in the order the exercises build on each other. It doesn't mention
// fractures for the standing ones, or a drop in blood pressure for the walking ones (32 and 42): those two are ours. A clinician still has to approve each exercise.
var rules = []rule{
	{code: "34", locks: []condition{fracture}, cautions: []condition{followsNoOrders}},
	{code: "35", locks: []condition{fracture}, cautions: []condition{followsNoOrders}},
	{code: "36", locks: []condition{pressureDrops}, cautions: []condition{losesBalance, followsNoOrders, fracture}},
	{code: "37", locks: []condition{pressureDrops}, cautions: []condition{followsNoOrders, fracture}},
	{code: "32", notYet: []condition{cannotSit, losesBalance, unstableHeart, pressureDrops}, cautions: []condition{fracture, flaccid}},
	{code: "42", locks: []condition{weakArms}, notYet: []condition{pressureDrops}, cautions: []condition{losesBalance, followsNoOrders, fracture}},
}

// placeOf puts exercises without a rule last.
func placeOf(code string) int {
	i := slices.IndexFunc(rules, func(r rule) bool { return r.code == code })
	if i < 0 {
		return len(rules)
	}
	return i
}

func (r rule) fit(examined state) care.ExerciseFit {
	var causes []care.FitCause
	for _, c := range r.locks {
		causes = append(causes, c.causes(examined, care.CauseLock, care.CauseMissing)...)
	}
	for _, c := range r.notYet {
		causes = append(causes, c.causes(examined, care.CauseNotYet, care.CauseMissing)...)
	}
	for _, c := range r.cautions {
		causes = append(causes, c.causes(examined, care.CauseCaution, care.CauseCaution)...)
	}
	return grouped(causes)
}

func fitWithoutRule() care.ExerciseFit {
	fit := grouped([]care.FitCause{{
		Kind: care.CauseCaution, Value: care.UnknownValue,
		Reason: "Bài này chưa có dữ liệu chống chỉ định. Bác sĩ phải tự kiểm và ghi lại.",
	}})
	fit.NeedsSelfCheck = true
	return fit
}

var strictness = []struct {
	kind  care.CauseKind
	group care.FitGroup
}{
	{care.CauseLock, care.FitLocked},
	{care.CauseNotYet, care.FitNotYet},
	{care.CauseMissing, care.FitMissingData},
	{care.CauseCaution, care.FitCaution},
}

func rankOf(kind care.CauseKind) int {
	for rank, level := range strictness {
		if level.kind == kind {
			return rank
		}
	}
	return len(strictness)
}

func grouped(causes []care.FitCause) care.ExerciseFit {
	if len(causes) == 0 {
		return care.ExerciseFit{Group: care.FitSuitable}
	}
	slices.SortStableFunc(causes, func(a, b care.FitCause) int { return cmp.Compare(rankOf(a.Kind), rankOf(b.Kind)) })

	decisive := causes[0].Kind
	fit := care.ExerciseFit{Group: strictness[rankOf(decisive)].group, Causes: causes}
	for _, cause := range causes {
		if cause.Kind == decisive && !slices.Contains(fit.Reasons, cause.Reason) {
			fit.Reasons = append(fit.Reasons, cause.Reason)
		}
	}
	return fit
}
