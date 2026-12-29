package main

import (
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/features/exercises"
	"preludehealth/backend/internal/platform/care"
)

func (s *seeder) approveExercises() error {
	techniques, err := s.db.Technique.Query().All(s.ctx)
	if err != nil {
		return err
	}
	for _, t := range techniques {
		version := exercises.RulesVersion(t.Code)
		isWithdrawn := t.ReviewedAt != nil && !t.IsActive
		isCurrent := t.ReviewedAt != nil && t.ApprovedRulesVersion != nil && *t.ApprovedRulesVersion == version
		if isWithdrawn || isCurrent {
			continue
		}
		err := t.Update().SetIsActive(true).SetApprovedRulesVersion(version).SetReviewedAt(s.now).
			SetReviewedBy(s.accounts["truongkhoa@example.test"]).Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

type sampleFinding struct {
	factor, answer, region string
	grade                  *int
}

func (s *seeder) otherFindings(record *ent.ClinicalRecord, stage stageassessment.ClinicalStage) error {
	findings := []sampleFinding{
		{factor: "keeps_sitting_balance", answer: "yes"},
		{factor: "cooperates", answer: "yes"},
		{factor: "controls_movement", answer: "yes"},
		{factor: "holds_posture", answer: "yes"},
		{factor: "extends_wrist_and_fingers", answer: yesIf(stage == "integration")},
	}
	for _, factor := range []string{
		"cognitive_impairment", "headache_or_dizziness", "acute_illness_phase", "acute_myocardial_infarction",
		"unstable_angina", "heart_failure", "hypertensive_crisis", "shock", "bleeding_risk", "acute_respiratory_failure",
		"severe_internal_disease", "spinal_deformity", "spinal_instability", "disc_herniation", "severe_osteoporosis",
		"pseudohypertrophic_atrophy", "nasopharyngeal_cancer", "electrode_allergy",
		"recent_injury", "unhealed_injury", "joint_dislocation", "joint_inflammation", "open_wound", "pressure_ulcer",
		"recent_surgery", "movement_may_harm", "bony_joint_block", "acute_movement_pain", "hematoma", "edema",
		"protective_contracture",
	} {
		findings = append(findings, sampleFinding{factor: factor, answer: "no"})
	}

	affected := clinicalrecord.AffectedSideLeft
	if record.AffectedSide != nil {
		affected = *record.AffectedSide
	}
	for _, limb := range []string{"left_arm", "right_arm", "left_leg", "right_leg"} {
		isAffected := strings.HasPrefix(limb, string(affected))
		strength := 5
		if isAffected {
			strength = 3
			if stage == "flaccid" {
				strength = 1
			}
		}
		findings = append(findings,
			sampleFinding{factor: "muscle_strength", answer: "graded", region: limb, grade: &strength},
			sampleFinding{factor: "spasticity", answer: yesIf(isAffected && stage == "spastic"), region: limb},
			sampleFinding{factor: "reduced_sensation", answer: "no", region: limb})
		if strings.HasSuffix(limb, "arm") {
			takesWeight := !isAffected || stage == "integration"
			findings = append(findings, sampleFinding{factor: "arm_bears_weight", answer: yesIf(takesWeight), region: limb})
		}
	}

	return s.db.ClinicalFinding.MapCreateBulk(findings, func(create *ent.ClinicalFindingCreate, i int) {
		finding := findings[i]
		create.SetClinicalRecordID(record.ID).SetFactorCode(finding.factor).SetValue(finding.answer).
			SetNillableGrade(finding.grade).SetExaminedOn(care.DateOf(record.RecordedAt))
		if finding.region != "" {
			create.SetBodyRegion(finding.region)
		}
	}).Exec(s.ctx)
}
