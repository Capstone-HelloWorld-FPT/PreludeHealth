package treatment

import "testing"

func answer(factor, value string) FindingInput {
	return FindingInput{FactorCode: factor, Answer: value}
}

func (it FindingInput) in(region string) FindingInput {
	it.BodyRegion = &region
	return it
}

func (it FindingInput) grade(grade int) FindingInput {
	it.Grade = &grade
	return it
}

func TestEachQuestionHasItsOwnKindOfAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		findings []FindingInput
		isRight  bool
	}{
		"nothing answered":           {nil, true},
		"about the patient":          {[]FindingInput{answer("can_sit", "yes"), answer("can_stand", "no")}, true},
		"a region where none fits":   {[]FindingInput{answer("can_sit", "yes").in("left_arm")}, false},
		"unknown question":           {[]FindingInput{answer("can_fly", "yes")}, false},
		"twice":                      {[]FindingInput{answer("can_sit", "yes"), answer("can_sit", "yes")}, false},
		"two fractures":              {[]FindingInput{answer("unhealed_fracture", "yes").in("spine"), answer("unhealed_fracture", "yes").in("pelvis")}, true},
		"no fracture":                {[]FindingInput{answer("unhealed_fracture", "no")}, true},
		"a fracture somewhere":       {[]FindingInput{answer("unhealed_fracture", "yes")}, false},
		"no fracture, in one region": {[]FindingInput{answer("unhealed_fracture", "no").in("spine")}, false},
		"a fracture and none":        {[]FindingInput{answer("unhealed_fracture", "yes").in("spine"), answer("unhealed_fracture", "no")}, false},
		"the same fracture twice":    {[]FindingInput{answer("unhealed_fracture", "yes").in("spine"), answer("unhealed_fracture", "yes").in("spine")}, false},
		"a fracture as it was asked": {[]FindingInput{answer("unhealed_fracture", "yes").in("trunk")}, true},
		"a wound in a rough region":  {[]FindingInput{answer("open_wound", "yes").in("trunk")}, false},
		"strength of two arms":       {[]FindingInput{answer("muscle_strength", "graded").in("left_arm").grade(0), answer("muscle_strength", "graded").in("right_arm").grade(5)}, true},
		"strength without a grade":   {[]FindingInput{answer("muscle_strength", "graded").in("left_arm")}, false},
		"strength out of range":      {[]FindingInput{answer("muscle_strength", "graded").in("left_arm").grade(6)}, false},
		"strength as yes":            {[]FindingInput{answer("muscle_strength", "yes").in("left_arm")}, false},
		"strength of the spine":      {[]FindingInput{answer("muscle_strength", "graded").in("spine").grade(3)}, false},
		"one stiff arm":              {[]FindingInput{answer("spasticity", "yes").in("left_arm"), answer("spasticity", "no").in("right_arm")}, true},
		"stiff somewhere":            {[]FindingInput{answer("spasticity", "yes")}, false},
		"each arm and its weight":    {[]FindingInput{answer("arm_bears_weight", "no").in("left_arm"), answer("arm_bears_weight", "yes").in("right_arm")}, true},
		"a leg as an arm":            {[]FindingInput{answer("arm_bears_weight", "no").in("left_leg")}, false},
		"the weight of no arm":       {[]FindingInput{answer("arm_bears_weight", "no")}, false},
		"heart failure":              {[]FindingInput{answer("heart_failure", "yes")}, true},
		"heart failure class 4":      {[]FindingInput{answer("heart_failure", "yes").grade(4)}, true},
		"heart failure class 5":      {[]FindingInput{answer("heart_failure", "yes").grade(5)}, false},
		"no heart failure, class 2":  {[]FindingInput{answer("heart_failure", "no").grade(2)}, false},
		"a grade nobody asked for":   {[]FindingInput{answer("can_sit", "yes").grade(1)}, false},
	} {
		if err := checkFindings(c.findings); (err == nil) != c.isRight {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestTheFirstQuestionsKeepTheirCodes(t *testing.T) {
	for _, factor := range []string{
		"can_sit", "keeps_balance", "can_stand", "follows_commands", "arms_bear_weight", "orthostatic_hypotension",
		"unstable_heart_disease", "unhealed_fracture",
	} {
		if err := checkFindings([]FindingInput{answer(factor, "no")}); err != nil {
			t.Errorf("%s: %v", factor, err)
		}
	}
}
