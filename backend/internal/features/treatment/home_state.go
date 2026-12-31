package treatment

import (
	"context"
	"errors"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// emergencyNumber is shown on the home page in every state.
const emergencyNumber = "113"

type homeBody struct {
	State           string `json:"state" enum:"no_roadmap,active,paused,closed"`
	EmergencyNumber string `json:"emergency_number"`
}

// home says which of the four home pages the patient gets.
func (f *Feature) home(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[homeBody], error) {
	_, person, cs, err := f.mine(ctx, acc)
	if err != nil {
		return nil, err
	}
	out := homeBody{State: "no_roadmap", EmergencyNumber: emergencyNumber}
	if cs == nil {
		wasTreated, err := f.DB.TreatmentEpisode.Query().
			Where(treatmentepisode.PatientIDEQ(person.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusDischarged)).Exist(ctx)
		if wasTreated {
			out.State = "closed"
		}
		if err != nil {
			return nil, err
		}
		return rest.OK(out)
	}
	version, err := care.ApprovedRoadmap(ctx, f.DB, cs.Episode.ID)
	if err != nil || version == nil {
		if err != nil {
			return nil, err
		}
		return rest.OK(out)
	}
	out.State = "active"
	if _, err := f.trainable(ctx, f.DB, cs); err != nil {
		if _, isRefusal := errors.AsType[*rest.Refusal](err); !isRefusal {
			return nil, err
		}
		out.State = "paused"
	}
	return rest.OK(out)
}
