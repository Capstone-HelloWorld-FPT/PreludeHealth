package datarequests

import (
	"context"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/care"
)

const acknowledgeWithinDays = 2

type allowance struct {
	answer                 int
	answerWithOutsideParty int
	extension              int
}

var allowances = map[datarequest.Kind]allowance{
	datarequest.KindAccess:   {answer: 10, answerWithOutsideParty: 15, extension: 10},
	datarequest.KindCorrect:  {answer: 10, answerWithOutsideParty: 15, extension: 10},
	datarequest.KindProvide:  {answer: 10, answerWithOutsideParty: 15, extension: 10},
	datarequest.KindRestrict: {answer: 15, answerWithOutsideParty: 20, extension: 15},
	datarequest.KindObject:   {answer: 15, answerWithOutsideParty: 20, extension: 15},
	datarequest.KindErase:    {answer: 20, answerWithOutsideParty: 30, extension: 20},
}

func ackDueOn(ctx context.Context, clinic *care.Clinic, db *ent.Client, receivedOn time.Time) (time.Time, error) {
	return clinic.AfterWorkingDays(ctx, db, care.LegalDeadline, receivedOn, acknowledgeWithinDays)
}

func answerDueOn(
	ctx context.Context, clinic *care.Clinic, db *ent.Client, kind datarequest.Kind, receivedOn time.Time,
	needsOutsideParty bool,
) (time.Time, error) {
	days := allowances[kind].answer
	if needsOutsideParty {
		days = allowances[kind].answerWithOutsideParty
	}
	return clinic.AfterDays(ctx, db, care.LegalDeadline, receivedOn, days)
}

func latestExtensionOn(
	ctx context.Context, clinic *care.Clinic, db *ent.Client, kind datarequest.Kind, dueOn time.Time,
) (time.Time, error) {
	return clinic.AfterDays(ctx, db, care.LegalDeadline, dueOn, allowances[kind].extension)
}
