package exercises

import (
	"cmp"
	"slices"

	"preludehealth/backend/internal/platform/care"
)

// rule is a row of the guideline's table of contraindications. A lock rules the exercise out, notYet means the patient
// isn't there yet, and a caution needs the doctor's note.
type rule struct {
	code, name              string
	page                    int
	version                 int
	limbs                   []string
	after                   []string
	locks, notYet, cautions []condition
	notStated               []string
}

func ruleOf(code string) (rule, bool) {
	if place := placeOf(code); place < len(catalogue) {
		return catalogue[place], true
	}
	return rule{}, false
}

// placeOf puts exercises without a rule last.
func placeOf(code string) int {
	i := slices.IndexFunc(catalogue, func(r rule) bool { return r.code == code })
	if i < 0 {
		return len(catalogue)
	}
	return i
}

func (r rule) fit(examined state) care.ExerciseFit {
	if len(r.limbs) == 0 {
		return r.fitOn(examined, "")
	}

	onEach := map[string]care.ExerciseFit{}
	var causes []care.FitCause
	for _, limb := range r.limbs {
		onEach[limb] = r.fitOn(examined, limb)
		for _, cause := range onEach[limb].Causes {
			if !slices.Contains(causes, cause) {
				causes = append(causes, cause)
			}
		}
	}

	strictest := grouped(causes)
	strictest.NotStated, strictest.Regions = r.notStated, onEach
	return strictest
}

func (r rule) fitOn(examined state, limb string) care.ExerciseFit {
	var causes []care.FitCause
	for _, c := range r.locks {
		causes = append(causes, c.causes(examined, limb, care.CauseLock, care.CauseMissing)...)
	}
	for _, c := range r.notYet {
		causes = append(causes, c.causes(examined, limb, care.CauseNotYet, care.CauseMissing)...)
	}
	for _, c := range r.cautions {
		causes = append(causes, c.causes(examined, limb, care.CauseCaution, care.CauseCaution)...)
	}

	fit := grouped(causes)
	fit.NotStated = r.notStated
	return fit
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
