// Package databreaches follows up leaks of personal data: who must be told, and by when.
package databreaches

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/databreach"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Data breaches"
	rest.Add(grp, tag, "data-breaches-list", http.MethodGet, "/data-breaches", "List the reported leaks", 200, f.list)
	rest.Add(grp, tag, "data-breaches-report", http.MethodPost, "/data-breaches", "Report a leak", 201, f.report)
	rest.Add(grp, tag, "data-breaches-update", http.MethodPatch, "/data-breaches/{id}", "Record what was done about a leak", 200, f.update)
}

type BreachDTO struct {
	ID                  uuid.UUID       `json:"id"`
	DetectedAt          time.Time       `json:"detected_at"`
	IsAttack            bool            `json:"is_attack"`
	DataKinds           string          `json:"data_kinds"`
	AffectedCount       *int            `json:"affected_count"`
	Consequences        *string         `json:"consequences"`
	ActionsTaken        *string         `json:"actions_taken"`
	ReportedBy          care.AccountRef `json:"reported_by"`
	AuthorityDueAt      time.Time       `json:"authority_due_at"`
	AttackDueAt         *time.Time      `json:"attack_due_at"`
	AttackReportedAt    *time.Time      `json:"attack_reported_at"`
	AuthorityNotifiedAt *time.Time      `json:"authority_notified_at"`
	PatientsNotifiedAt  *time.Time      `json:"patients_notified_at"`
	ResolvedAt          *time.Time      `json:"resolved_at"`
	BreachLevel         *string         `json:"breach_level"`
	ConcludedAt         *time.Time      `json:"concluded_at"`
}

type breachesBody struct {
	Breaches []BreachDTO `json:"breaches" doc:"Newest first"`
}

type breachBody struct {
	Breach BreachDTO `json:"breach"`
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[breachesBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.DataBreachesManage, rbac.DataBreachesConclude); err != nil {
		return nil, err
	}
	rows, err := f.DB.DataBreach.Query().Order(ent.Desc(databreach.FieldDetectedAt)).WithReporter().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]BreachDTO, len(rows))
	for i, breach := range rows {
		out[i] = toDTO(breach)
	}
	return rest.OK(breachesBody{out})
}

func (f *Feature) show(ctx context.Context, id uuid.UUID) (*rest.Body[breachBody], error) {
	breach, err := f.DB.DataBreach.Query().Where(databreach.IDEQ(id)).WithReporter().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(breachBody{toDTO(breach)})
}

func toDTO(b *ent.DataBreach) BreachDTO {
	dto := BreachDTO{
		ID: b.ID, DetectedAt: b.DetectedAt, IsAttack: b.IsAttack, DataKinds: b.DataKinds, AffectedCount: b.AffectedCount,
		Consequences: b.Consequences, ActionsTaken: b.ActionsTaken,
		ReportedBy:       care.ToAccountRef(b.Edges.Reporter),
		AuthorityDueAt:   b.DetectedAt.Add(notifyWithin),
		AttackReportedAt: b.AttackReportedAt, AuthorityNotifiedAt: b.AuthorityNotifiedAt, PatientsNotifiedAt: b.PatientsNotifiedAt,
		ResolvedAt: b.ResolvedAt, BreachLevel: b.BreachLevel, ConcludedAt: b.ConcludedAt,
	}
	if b.IsAttack {
		due := b.DetectedAt.Add(reportAttackWithin)
		dto.AttackDueAt = &due
	}
	return dto
}

type ReportInput struct {
	Body struct {
		ClientKey     uuid.UUID `json:"client_key" doc:"Chosen by the client; sending the same key again reports nothing twice"`
		DetectedAt    time.Time `json:"detected_at"`
		IsAttack      bool      `json:"is_attack"`
		DataKinds     string    `json:"data_kinds" minLength:"1" pattern:"\\S"`
		AffectedCount *int      `json:"affected_count,omitempty" minimum:"0" nullable:"true"`
		Consequences  *string   `json:"consequences,omitempty" nullable:"true"`
		ActionsTaken  *string   `json:"actions_taken,omitempty" nullable:"true"`
	}
}

func (f *Feature) report(ctx context.Context, acc *ent.Account, in *ReportInput) (*rest.Body[breachBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.DataBreachesReport, rbac.DataBreachesManage, rbac.DataBreachesConclude); err != nil {
		return nil, err
	}
	if in.Body.DetectedAt.After(f.Now()) {
		return nil, rest.Invalid("detected_at", "Thời điểm phát hiện không được ở trong tương lai.")
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "data_breach.report", func(db *ent.Client) (uuid.UUID, error) {
		breach, err := db.DataBreach.Create().
			SetDetectedAt(in.Body.DetectedAt).SetReportedBy(acc.ID).SetIsAttack(in.Body.IsAttack).SetDataKinds(in.Body.DataKinds).
			SetNillableAffectedCount(in.Body.AffectedCount).SetNillableConsequences(in.Body.Consequences).
			SetNillableActionsTaken(in.Body.ActionsTaken).SetCreatedAt(f.Now()).
			Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := audit.By(acc.ID, "data_breach.reported").On("data_breach", breach.ID).Record(ctx, db); err != nil {
			return uuid.Nil, err
		}
		return breach.ID, f.tellFollowers(ctx, db, care.Notice{
			Type: "data_breach.reported", Title: "Có báo cáo lộ dữ liệu", Body: "Mở ứng dụng để xem và xử lý ngay.",
		})
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, id)
}

func (f *Feature) tellFollowers(ctx context.Context, db *ent.Client, n care.Notice) error {
	return f.TellHolders(ctx, db, n, rbac.DataBreachesManage, rbac.DataBreachesConclude)
}

type UpdateInput struct {
	rest.ID
	Body struct {
		AffectedCount       rest.Optional[int]       `json:"affected_count,omitempty" minimum:"0"`
		Consequences        rest.Optional[string]    `json:"consequences,omitempty"`
		ActionsTaken        rest.Optional[string]    `json:"actions_taken,omitempty"`
		AttackReportedAt    rest.Optional[time.Time] `json:"attack_reported_at,omitempty"`
		AuthorityNotifiedAt rest.Optional[time.Time] `json:"authority_notified_at,omitempty"`
		PatientsNotifiedAt  rest.Optional[time.Time] `json:"patients_notified_at,omitempty"`
		ResolvedAt          rest.Optional[time.Time] `json:"resolved_at,omitempty"`
		BreachLevel         rest.Optional[string]    `json:"breach_level,omitempty" doc:"How serious it is. Needs data_breaches.conclude"`
	}
}

func (f *Feature) update(ctx context.Context, acc *ent.Account, in *UpdateInput) (*rest.Body[breachBody], error) {
	allowed := []rbac.Permission{rbac.DataBreachesConclude}
	if !in.Body.BreachLevel.Sent {
		allowed = append(allowed, rbac.DataBreachesManage)
	}
	if err := f.RequirePermission(ctx, acc, allowed...); err != nil {
		return nil, err
	}
	err := f.InTx(ctx, func(db *ent.Client) error {
		update := db.DataBreach.UpdateOneID(in.ID.ID)
		mutation := update.Mutation()
		var changed []string
		body := in.Body
		set(&changed, "affected_count", body.AffectedCount, mutation.SetAffectedCount, mutation.ClearAffectedCount)
		set(&changed, "consequences", body.Consequences, mutation.SetConsequences, mutation.ClearConsequences)
		set(&changed, "actions_taken", body.ActionsTaken, mutation.SetActionsTaken, mutation.ClearActionsTaken)
		set(&changed, "resolved_at", body.ResolvedAt, mutation.SetResolvedAt, mutation.ClearResolvedAt)
		set(&changed, "breach_level", body.BreachLevel, mutation.SetBreachLevel, mutation.ClearBreachLevel)
		if body.BreachLevel.Value != nil {
			update.SetConcludedBy(acc.ID).SetConcludedAt(f.Now())
		} else if body.BreachLevel.Sent {
			update.ClearConcludedBy().ClearConcludedAt()
		}
		action, before := "data_breach.updated", len(changed)
		set(&changed, "attack_reported_at", body.AttackReportedAt, mutation.SetAttackReportedAt, mutation.ClearAttackReportedAt)
		set(&changed, "authority_notified_at", body.AuthorityNotifiedAt, mutation.SetAuthorityNotifiedAt, mutation.ClearAuthorityNotifiedAt)
		set(&changed, "patients_notified_at", body.PatientsNotifiedAt, mutation.SetPatientsNotifiedAt, mutation.ClearPatientsNotifiedAt)
		if len(changed) > before {
			action = "data_breach.notice_sent"
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, action).On("data_breach", in.ID.ID).Changed(changed...).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, in.ID.ID)
}

func set[T any](changed *[]string, name string, field rest.Optional[T], save func(T), clear func()) {
	if !field.Sent {
		return
	}
	*changed = append(*changed, name)
	if field.Value == nil {
		clear()
	} else {
		save(*field.Value)
	}
}
