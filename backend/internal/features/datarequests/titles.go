package datarequests

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

var (
	asHead      = care.TitleRule{Permission: rbac.DataRequestsClinicalAnswer, Title: care.TitleHead}
	asDoctor    = care.TitleRule{Permission: rbac.RoadmapsApprove, Title: care.TitleDoctor}
	asAdmin     = care.TitleRule{Permission: rbac.DataRequestsManage, Title: care.TitleAdmin}
	asReception = care.TitleRule{Permission: rbac.DataRequestsReceive, Title: care.TitleReception}
)

var actorRules = map[string][]care.TitleRule{
	"head":        {asHead, asDoctor, asAdmin, asReception},
	"main_doctor": {asDoctor, asHead, asAdmin, asReception},
	"reception":   {asReception, asAdmin, asHead, asDoctor},
	"admin":       {asAdmin, asReception, asHead, asDoctor},
}

func titleActors(
	ctx context.Context, titles *care.Titles, filed *ent.DataRequest, details *DataRequestDetailsDTO,
) error {
	rules := actorRules[details.HandlerRole]

	var err error
	if details.AnsweredByTitle, err = titles.Of(ctx, filed.AnsweredBy, rules...); err != nil {
		return err
	}
	if details.AcknowledgedByTitle, err = titles.Of(ctx, filed.AcknowledgedBy, rules...); err != nil {
		return err
	}
	details.HandlerChangedByTitle, err = titles.Of(
		ctx, filed.HandlerChangedBy, asDoctor, asReception, asAdmin, asHead,
	)
	return err
}
