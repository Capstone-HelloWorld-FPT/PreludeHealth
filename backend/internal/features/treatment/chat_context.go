package treatment

import (
	"context"
	"errors"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ChatContextInput struct {
	rest.ID
	As string `query:"as" enum:"work,personal"`
}

type ChatContextDTO struct {
	Schedule *ChatScheduleDTO `json:"schedule" doc:"Null when not shared"`
	Roadmap  *ChatRoadmapDTO  `json:"roadmap" doc:"Null when not shared"`
	Progress *ChatProgressDTO `json:"progress" doc:"Null when not shared"`
	Record   *ChatRecordDTO   `json:"record" doc:"Null when not shared"`
}

func errNotShared() error {
	return huma.Error403Forbidden("Thông tin này không được chia sẻ với bạn")
}

func (f *Feature) chatContext(ctx context.Context, acc *ent.Account, in *ChatContextInput) (*rest.Body[ChatContextDTO], error) {
	shared, err := f.ChatContext(ctx, acc, in.ID.ID, care.Audience(in.As))
	if err != nil {
		return nil, err
	}
	return rest.OK(shared)
}

func (f *Feature) ChatContext(
	ctx context.Context, acc *ent.Account, patientID uuid.UUID, as care.Audience,
) (ChatContextDTO, error) {
	asker, err := f.AskerOf(ctx, acc, as)
	if err != nil {
		return ChatContextDTO{}, err
	}
	about, isTheirs := asker.Find(patientID)
	if !isTheirs || f.WhyNotAbout(ctx, about) != "" {
		return ChatContextDTO{}, f.refuseContext(ctx, acc, patientID)
	}

	episode, err := f.DB.TreatmentEpisode.Query().Where(
		treatmentepisode.PatientIDEQ(patientID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted),
	).Order(ent.Desc(treatmentepisode.FieldID)).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return ChatContextDTO{}, err
	}
	cs := &care.Case{Patient: about.Patient, Episode: episode}

	groups := slices.DeleteFunc(slices.Clone(about.Groups), func(group care.Group) bool { return group == care.AskAIGroup })
	details := map[string]any{"groups": groups}
	if err := f.LogWith(ctx, f.DB, asker.Actor(about), cs, "chat.context_read", "patient", patientID, details); err != nil {
		return ChatContextDTO{}, err
	}
	return f.sharedGroups(ctx, cs, groups)
}

func (f *Feature) refuseContext(ctx context.Context, acc *ent.Account, patientID uuid.UUID) error {
	err := f.refuseStranger(ctx, acc, patientID)
	if errors.Is(err, rbac.ErrForbidden) {
		return errNotShared()
	}
	return err
}
