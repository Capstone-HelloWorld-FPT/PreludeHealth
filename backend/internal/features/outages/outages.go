// Package outages records when the clinic worked on paper, and what was typed in afterwards.
package outages

import (
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/backfillentry"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/outage"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Outages"
	rest.Add(grp, tag, "outages-list", http.MethodGet, "/outages", "List the times the clinic worked on paper", 200, f.list)
	rest.Add(grp, tag, "outages-start", http.MethodPost, "/outages", "Record that the clinic can't use the system", 201, f.start)
	rest.Add(grp, tag, "outages-end", http.MethodPut, "/outages/{id}/end", "Record that it works again", 200, f.end)
	rest.Add(grp, tag, "outages-close", http.MethodPut, "/outages/{id}/closure", "Close once every paper sheet is in", 200, f.close)
	rest.Add(grp, tag, "backfill-list", http.MethodGet, "/outages/{id}/entries", "List what was typed in from paper", 200, f.entries)
	rest.Add(grp, tag, "backfill-add", http.MethodPost, "/outages/{id}/entries", "Type in one paper sheet", 201, f.enter)
	rest.Add(grp, tag, "backfill-choose", http.MethodPut, "/backfill-entries/{id}/choice", "Choose between paper and system", 200, f.choose)
}

type OutageDTO struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind" enum:"server,clinic_network,power"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at"`
	Note        *string    `json:"note"`
	PaperSheets *int       `json:"paper_sheets"`
	ClosedAt    *time.Time `json:"closed_at"`
}

type outageBody struct {
	Outage OutageDTO `json:"outage"`
}

type outagesBody struct {
	Outages []OutageDTO `json:"outages" doc:"Newest first"`
}

func toDTO(o *ent.Outage) OutageDTO {
	return OutageDTO{ID: o.ID, Kind: string(o.Kind), StartedAt: o.StartedAt, EndedAt: o.EndedAt, Note: o.Note,
		PaperSheets: o.PaperSheets, ClosedAt: o.ClosedAt}
}

// Anybody who treats or receives patients needs to see the outages; only the head records them.
func (f *Feature) requireStaff(ctx context.Context, acc *ent.Account) error {
	return f.RequirePermission(ctx, acc, rbac.OutagesManage, rbac.AppointmentsManage, rbac.PatientsRecordsView, rbac.TherapySessionsRecord)
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[outagesBody], error) {
	if err := f.requireStaff(ctx, acc); err != nil {
		return nil, err
	}
	rows, err := f.DB.Outage.Query().Order(ent.Desc(outage.FieldStartedAt)).Limit(100).All(ctx)
	if err != nil {
		return nil, err
	}
	out := outagesBody{Outages: []OutageDTO{}}
	for _, row := range rows {
		out.Outages = append(out.Outages, toDTO(row))
	}
	return rest.OK(out)
}

type OutageStartInput struct {
	Body struct {
		Kind      string    `json:"kind" enum:"server,clinic_network,power"`
		StartedAt time.Time `json:"started_at"`
		Note      string    `json:"note,omitempty" maxLength:"500"`
	}
}

func (f *Feature) start(ctx context.Context, acc *ent.Account, in *OutageStartInput) (*rest.Body[outageBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.OutagesManage); err != nil {
		return nil, err
	}
	if in.Body.StartedAt.After(f.Now()) {
		return nil, rest.Invalid("started_at", "Giờ bắt đầu không được ở tương lai.")
	}
	create := f.DB.Outage.Create().SetKind(outage.Kind(in.Body.Kind)).SetStartedAt(in.Body.StartedAt).
		SetRecordedBy(acc.ID).SetCreatedAt(f.Now())
	if note := strings.TrimSpace(in.Body.Note); note != "" {
		create.SetNote(note)
	}
	row, err := create.Save(ctx)
	if err != nil {
		return nil, err
	}
	if err := audit.By(acc.ID, "outage.started").On("outage", row.ID).Record(ctx, f.DB); err != nil {
		return nil, err
	}
	return rest.OK(outageBody{toDTO(row)})
}

func (f *Feature) locked(ctx context.Context, db *ent.Client, id uuid.UUID) (*ent.Outage, error) {
	return db.Outage.Query().Where(outage.IDEQ(id)).ForUpdate().Only(ctx)
}

type OutageEndInput struct {
	rest.ID
	Body struct {
		EndedAt time.Time `json:"ended_at"`
	}
}

// end adds the days the server was down to the deadlines that run against patients. Only the first end does that.
func (f *Feature) end(ctx context.Context, acc *ent.Account, in *OutageEndInput) (*rest.Body[outageBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.OutagesManage); err != nil {
		return nil, err
	}
	var row *ent.Outage
	err := f.InTx(ctx, func(db *ent.Client) error {
		open, err := f.locked(ctx, db, in.ID.ID)
		if err != nil {
			return err
		}
		if open.EndedAt != nil {
			row = open
			return nil
		}
		if in.Body.EndedAt.Before(open.StartedAt) || in.Body.EndedAt.After(f.Now()) {
			return rest.Invalid("ended_at", "Giờ kết thúc phải sau giờ bắt đầu và không ở tương lai.")
		}
		if row, err = open.Update().SetEndedAt(in.Body.EndedAt).Save(ctx); err != nil {
			return err
		}
		if row.Kind == outage.KindServer {
			days := int(math.Ceil(in.Body.EndedAt.Sub(row.StartedAt).Hours() / 24))
			waiting, err := db.EpisodeClosure.Query().Where(
				episodeclosure.StatusIn(episodeclosure.StatusPending, episodeclosure.StatusApproved), episodeclosure.DueOnNotNil(),
			).All(ctx)
			if err != nil {
				return err
			}
			for _, c := range waiting {
				if err := c.Update().SetDueOn(c.DueOn.AddDate(0, 0, days)).SetIsDueTold(false).Exec(ctx); err != nil {
					return err
				}
			}
		}
		return audit.By(acc.ID, "outage.ended").On("outage", row.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(outageBody{toDTO(row)})
}

type OutageCloseInput struct {
	rest.ID
	Body struct {
		PaperSheets int `json:"paper_sheets" minimum:"0" doc:"How many numbered sheets were filled in"`
	}
}

func (f *Feature) close(ctx context.Context, acc *ent.Account, in *OutageCloseInput) (*rest.Body[outageBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.OutagesManage); err != nil {
		return nil, err
	}
	var row *ent.Outage
	err := f.InTx(ctx, func(db *ent.Client) error {
		open, err := f.locked(ctx, db, in.ID.ID)
		if err != nil {
			return err
		}
		if open.ClosedAt != nil {
			row = open
			return nil
		}
		if open.EndedAt == nil {
			return rest.Refuse("wrong_state", "Hãy ghi giờ hết sự cố trước.")
		}
		entered, err := db.BackfillEntry.Query().Where(backfillentry.OutageIDEQ(open.ID)).Count(ctx)
		if err != nil {
			return err
		}
		if entered != in.Body.PaperSheets {
			return rest.Refuse("sheets_missing", "Số tờ giấy chưa khớp số mục đã nhập bù.")
		}
		if row, err = open.Update().SetPaperSheets(entered).SetClosedAt(f.Now()).Save(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "outage.closed").On("outage", row.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(outageBody{toDTO(row)})
}
