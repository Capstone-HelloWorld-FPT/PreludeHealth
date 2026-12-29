package treatment

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// mayDraft refuses while the patient may not be treated here at all.
func mayDraft(ctx context.Context, db *ent.Client, cs *care.Case) error {
	if err := cs.RequireActive(); err != nil {
		return err
	}
	if _, err := requireFit(ctx, db, cs.Episode); err != nil {
		return err
	}
	stage, err := care.ConfirmedStage(ctx, db, cs.Episode.ID)
	if err == nil && stage == "" {
		err = rest.Refuse("missing_data", "Giai đoạn lâm sàng chưa được xác nhận.")
	}
	return err
}
