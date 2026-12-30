package treatment

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type DraftGap struct {
	Code    string `json:"code" doc:"The same codes as when drafting is refused"`
	Message string `json:"message"`
}

func mayDraft(ctx context.Context, db *ent.Client, cs *care.Case) error {
	gaps, err := missingForDraft(ctx, db, cs)
	if err != nil || len(gaps) == 0 {
		return err
	}
	return rest.Refuse(gaps[0].Code, messageOf(gaps))
}

func messageOf(gaps []DraftGap) string {
	messages := make([]string, len(gaps))
	for i, gap := range gaps {
		messages[i] = gap.Message
	}
	return strings.Join(messages, " ")
}

func missingForDraft(ctx context.Context, db *ent.Client, cs *care.Case) ([]DraftGap, error) {
	gaps := []DraftGap{}
	inactive, err := gapOf(cs.RequireActive())
	if err != nil {
		return nil, err
	}
	if inactive != nil {
		return append(gaps, *inactive), nil
	}

	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	_, err = requireFit(ctx, db, cs.Episode)
	unfit, err := gapOf(err)
	if err != nil {
		return nil, err
	}
	isOutOfScope := examination != nil && (!examination.IsStroke || isEmergency(examination))
	if isOutOfScope {
		return append(gaps, *unfit), nil
	}
	if examination != nil {
		if parts := missingParts(examination); len(parts) > 0 {
			message := fmt.Sprintf("Lần khám chưa đủ mục bắt buộc: %s.", strings.Join(parts, ", "))
			gaps = append(gaps, DraftGap{"examination_incomplete", message})
		}
	}
	if unfit != nil {
		gaps = append(gaps, *unfit)
	}

	if examination != nil {
		stage, err := stageGap(ctx, db, examination)
		if err != nil {
			return nil, err
		}
		if stage != nil {
			gaps = append(gaps, *stage)
		}
	}
	isScored, err := scoresOf(db, cs.Episode.ID).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if !isScored {
		gaps = append(gaps, DraftGap{"barthel_missing", "Chưa có điểm Barthel. Hãy nhập ở lần khám hoặc chỉ định lượng giá."})
	}
	return gaps, nil
}

func gapOf(err error) (*DraftGap, error) {
	if refusal, isRefusal := errors.AsType[*rest.Refusal](err); isRefusal {
		return &DraftGap{refusal.Code, refusal.Detail}, nil
	}
	return nil, err
}

func missingParts(examination *ent.ClinicalRecord) []string {
	var parts []string
	if examination.OnsetAt == nil {
		parts = append(parts, "thời điểm khởi phát")
	}
	if examination.StrokeType == nil {
		parts = append(parts, "thể đột quỵ")
	}
	if examination.AffectedSide == nil {
		parts = append(parts, "bên bị ảnh hưởng")
	}
	return parts
}

func stageGap(ctx context.Context, db *ent.Client, examination *ent.ClinicalRecord) (*DraftGap, error) {
	assessment, err := assessmentOf(ctx, db, examination.ID)
	if err != nil {
		return nil, err
	}
	isWaiting := assessment != nil && care.Or0(assessment.ClinicalStageStatus) == stageassessment.ClinicalStageStatusProposed
	if isWaiting {
		return &DraftGap{"stage_proposed", "Giai đoạn do bác sĩ khám thay ghi đang chờ bạn xác nhận."}, nil
	}
	confirmed, err := care.ConfirmedStage(ctx, db, examination.EpisodeID)
	if err != nil || confirmed != "" {
		return nil, err
	}
	return &DraftGap{"missing_data", "Giai đoạn lâm sàng chưa được xác nhận."}, nil
}
