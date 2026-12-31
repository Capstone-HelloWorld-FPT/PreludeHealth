package caregivers

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type AccessDTO struct {
	At       time.Time `json:"at"`
	By       *string   `json:"by" doc:"Null when the system did it"`
	Role     *string   `json:"role" doc:"What they were to the patient, such as main_doctor"`
	Action   string    `json:"action"`
	IsDenied bool      `json:"is_denied"`
}

type accessBody struct {
	Entries []AccessDTO `json:"entries" doc:"The last 200 by others, newest first"`
}

// accessHistory shows the patient, or whoever decides for them, who used their data.
func (f *Feature) accessHistory(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[accessBody], error) {
	person, err := f.PatientOf(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	if _, err := f.Require(ctx, acc, person, "patient", person.ID,
		care.Party{Relation: care.Decider}, care.Party{Relation: care.Patient}); err != nil {
		return nil, err
	}
	rows, err := f.DB.AccessLog.Query().Where(
		accesslog.PatientIDEQ(person.ID), accesslog.Or(accesslog.AccountIDIsNil(), accesslog.AccountIDNEQ(acc.ID)),
	).Order(ent.Desc(accesslog.FieldOccurredAt, accesslog.FieldID)).Limit(200).All(ctx)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, row := range rows {
		ids = append(ids, care.Or0(row.AccountID))
	}
	people, err := care.LoadPeople(ctx, f.DB, ids, nil)
	if err != nil {
		return nil, err
	}
	out := make([]AccessDTO, len(rows))
	for i, row := range rows {
		out[i] = AccessDTO{At: row.OccurredAt, Role: row.ActorRole, Action: row.Action, IsDenied: row.Result == accesslog.ResultDenied}
		if row.AccountID != nil {
			name := people.Account(*row.AccountID).FullName
			out[i].By = &name
		}
	}
	return rest.OK(accessBody{out})
}

func (f *Feature) registerAccessHistory(grp *huma.Group) {
	rest.Add(grp, "Caregivers", "my-access-log", http.MethodGet, "/me/access-log", "Show who used my data", 200, f.accessHistory)
}
