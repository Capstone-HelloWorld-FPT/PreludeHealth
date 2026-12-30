package complaints

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

var (
	asHead      = care.TitleRule{Permission: rbac.ComplaintsClinicalAnswer, Title: care.TitleHead}
	asApprover  = care.TitleRule{Permission: rbac.ComplaintsHeadAnswer, Title: care.TitleSecondApprover}
	asAdmin     = care.TitleRule{Permission: rbac.ComplaintsManage, Title: care.TitleAdmin}
	asReception = care.TitleRule{Permission: rbac.ComplaintsReceive, Title: care.TitleReception}
)

func answererRules(filed *ent.Complaint) []care.TitleRule {
	switch {
	case filed.IsAboutHead:
		return []care.TitleRule{asApprover, asHead, asAdmin}
	case filed.Category == complaint.CategoryClinical:
		return []care.TitleRule{asHead, asApprover, asAdmin}
	default:
		return []care.TitleRule{asAdmin, asHead, asApprover}
	}
}

func rerouterRules(filed *ent.Complaint) []care.TitleRule {
	switch {
	case filed.IsAboutHead:
		return []care.TitleRule{asHead, asAdmin, asApprover}
	case filed.Category == complaint.CategoryClinical:
		return []care.TitleRule{asAdmin, asApprover, asHead}
	default:
		return []care.TitleRule{asHead, asApprover, asAdmin}
	}
}

func titleActors(
	ctx context.Context, titles *care.Titles, filed *ent.Complaint, details *ComplaintDetailsDTO,
) error {
	answerers := answererRules(filed)
	if filed.Status == complaint.StatusAnswered && filed.Answer == nil {
		answerers = []care.TitleRule{asAdmin, asReception}
	}

	var err error
	if details.AnsweredByTitle, err = titles.Of(ctx, filed.AnsweredBy, answerers...); err != nil {
		return err
	}
	acknowledgers := append(answererRules(filed), asReception)
	if details.AcknowledgedByTitle, err = titles.Of(ctx, filed.AcknowledgedBy, acknowledgers...); err != nil {
		return err
	}
	details.ReroutedByTitle, err = titles.Of(ctx, filed.ReroutedBy, rerouterRules(filed)...)
	return err
}
