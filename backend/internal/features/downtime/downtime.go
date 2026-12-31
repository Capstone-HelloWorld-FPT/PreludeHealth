// Package downtime makes the encrypted files the clinic works from when it loses its connection, and lists what to
// check after restoring a backup.
package downtime

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/downtimepack"
	"preludehealth/backend/ent/schema"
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
	rest.Add(grp, tag, "downtime-packs-create", http.MethodPost, "/downtime-packs", "Make my encrypted backup file for a day", 201, f.create)
	rest.Add(grp, tag, "downtime-packs-list", http.MethodGet, "/downtime-packs", "Show who made and opened the files", 200, f.list)
	rest.Add(grp, tag, "downtime-packs-opened", http.MethodPost, "/downtime-packs/{id}/openings", "Record that a file was opened", 204, f.opened)
	rest.Add(grp, tag, "restore-check", http.MethodGet, "/restore-check", "List what to check after restoring a backup", 200, f.restoreCheck)
}

type CreateInput struct {
	Body struct {
		Kind     string `json:"kind" enum:"reception,clinical"`
		Day      string `json:"day" format:"date"`
		Password string `json:"password" minLength:"10" maxLength:"200" doc:"Opens the file. It isn't kept anywhere."`
	}
}

type packFile struct {
	PackID             uuid.UUID `header:"X-Pack-Id"`
	ContentType        string    `header:"Content-Type"`
	ContentDisposition string    `header:"Content-Disposition"`
	CacheControl       string    `header:"Cache-Control"`
	Body               []byte
}

// What each kind of file needs: the desk's file has nothing medical, the clinical one only the caller's own patients.
var needs = map[string][]rbac.Permission{
	"reception": {rbac.AppointmentsManage},
	"clinical":  {rbac.TherapySessionsRecord, rbac.RoadmapsView},
}

func (f *Feature) create(ctx context.Context, acc *ent.Account, in *CreateInput) (*packFile, error) {
	if err := f.RequirePermission(ctx, acc, needs[in.Body.Kind]...); err != nil {
		return nil, err
	}
	day := care.ParseDay(in.Body.Day)
	if day.Before(f.Today()) || day.After(f.Today().AddDate(0, 0, 7)) {
		return nil, rest.Invalid("day", "Chỉ tạo được gói cho hôm nay đến 7 ngày tới.")
	}
	var text string
	var patients []string
	var err error
	if in.Body.Kind == "reception" {
		text, patients, err = f.receptionText(ctx, day)
	} else {
		text, patients, err = f.clinicalText(ctx, acc.ID, day)
	}
	if err != nil {
		return nil, err
	}
	page, err := sealed(text, in.Body.Password)
	if err != nil {
		return nil, err
	}
	pack, err := f.DB.DowntimePack.Create().SetKind(downtimepack.Kind(in.Body.Kind)).SetDay(day).SetPatientIds(patients).
		SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
	if err != nil {
		return nil, err
	}
	entry := audit.By(acc.ID, "downtime_pack.created")
	entry.Metadata = map[string]any{"kind": in.Body.Kind, "day": in.Body.Day, "patient_ids": patients}
	if err := entry.On("downtime_pack", pack.ID).Record(ctx, f.DB); err != nil {
		return nil, err
	}
	return &packFile{
		PackID: pack.ID, ContentType: "text/html; charset=utf-8", CacheControl: "private, no-store",
		ContentDisposition: `attachment; filename="goi-du-phong-` + in.Body.Kind + "-" + in.Body.Day + `.html"`, Body: page,
	}, nil
}

type OpenedInput struct {
	rest.ID
	Body struct {
		OpenedAt time.Time `json:"opened_at"`
	}
}

// opened is typed in once the connection is back, with the time the file was really opened.
func (f *Feature) opened(ctx context.Context, acc *ent.Account, in *OpenedInput) (*struct{}, error) {
	pack, err := f.DB.DowntimePack.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	// A clinical file opens only for the one it was made for.
	if pack.Kind == downtimepack.KindClinical && pack.CreatedBy != acc.ID {
		return nil, rbac.ErrForbidden
	}
	if err := f.RequirePermission(ctx, acc, needs[string(pack.Kind)]...); err != nil {
		return nil, err
	}
	if in.Body.OpenedAt.Before(pack.CreatedAt) || in.Body.OpenedAt.After(f.Now()) {
		return nil, rest.Invalid("opened_at", "Giờ mở phải sau giờ tạo gói và không ở tương lai.")
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		row, err := db.DowntimePack.Query().Where(downtimepack.IDEQ(pack.ID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		for _, o := range row.Openings {
			if o.AccountID == acc.ID && o.At.Equal(in.Body.OpenedAt) {
				return nil
			}
		}
		if err := row.Update().SetOpenings(append(row.Openings, schema.PackOpening{AccountID: acc.ID, At: in.Body.OpenedAt})).Exec(ctx); err != nil {
			return err
		}
		entry := audit.By(acc.ID, "downtime_pack.opened")
		entry.OccurredAt = in.Body.OpenedAt
		return entry.On("downtime_pack", row.ID).Record(ctx, db)
	})
}

type PackDTO struct {
	ID        uuid.UUID            `json:"id"`
	Kind      string               `json:"kind" enum:"reception,clinical"`
	Day       string               `json:"day" format:"date"`
	CreatedBy int64                `json:"created_by"`
	CreatedAt time.Time            `json:"created_at"`
	Openings  []schema.PackOpening `json:"openings"`
}

type packsBody struct {
	Packs []PackDTO `json:"packs" doc:"Newest first"`
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[packsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.OutagesManage); err != nil {
		return nil, err
	}
	rows, err := f.DB.DowntimePack.Query().Order(ent.Desc(downtimepack.FieldCreatedAt)).Limit(200).All(ctx)
	if err != nil {
		return nil, err
	}
	out := packsBody{Packs: []PackDTO{}}
	for _, row := range rows {
		out.Packs = append(out.Packs, PackDTO{ID: row.ID, Kind: string(row.Kind), Day: *care.Day(&row.Day),
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, Openings: row.Openings})
	}
	return rest.OK(out)
}

// Remind asks for new files at the end of the day and before opening. It runs hourly.
func (f *Feature) Remind(ctx context.Context) error {
	if hour := care.InClinicTime(f.Now()).Hour(); hour != 6 && hour != 17 {
		return nil
	}
	return f.TellHolders(ctx, f.DB, care.Notice{
		Type: "downtime_pack.due", Title: "Tải gói dự phòng", Body: "Hãy tạo và lưu gói dự phòng cho ngày làm việc tới.",
	}, rbac.AppointmentsManage, rbac.TherapySessionsRecord)
}
