package guidelines

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelinefile"
	"preludehealth/backend/ent/guidelinerelation"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
)

type SaveInput struct {
	DocumentNumber string  `json:"document_number" minLength:"1" maxLength:"50"`
	Title          string  `json:"title" minLength:"1" maxLength:"500"`
	Kind           string  `json:"kind" enum:"treatment,procedure"`
	IssuedOn       string  `json:"issued_on" format:"date"`
	EffectiveOn    *string `json:"effective_on,omitempty" nullable:"true" format:"date" doc:"The issue date when left out, as most decrees take effect once signed"`
	Replaces       []int64 `json:"replaces,omitempty" maxItems:"20" uniqueItems:"true"`
	Amends         []int64 `json:"amends,omitempty" maxItems:"20" uniqueItems:"true"`
}

// details is a SaveInput that passed validation.
type details struct {
	number, title     string
	kind              guideline.Kind
	issued, effective time.Time
	replaces, amends  []int64
}

func (in SaveInput) parse() (*details, error) {
	number, ok := NormalizeNumber(in.DocumentNumber)
	if !ok {
		return nil, invalid("document_number", "Hãy nhập số hiệu văn bản, ví dụ 3109/QĐ-BYT.")
	}
	title := NormalizeText(in.Title)
	if title == "" {
		return nil, invalid("title", "Hãy nhập tên hướng dẫn chuyên môn.")
	}
	issued, err := time.Parse(time.DateOnly, in.IssuedOn)
	if err != nil {
		return nil, invalid("issued_on", "Hãy nhập ngày ban hành.")
	}
	effective := issued
	if in.EffectiveOn != nil {
		if effective, err = time.Parse(time.DateOnly, *in.EffectiveOn); err != nil || effective.Before(issued) {
			return nil, invalid("effective_on", "Ngày có hiệu lực không được trước ngày ban hành.")
		}
	}
	for _, target := range in.Amends {
		if slices.Contains(in.Replaces, target) {
			return nil, invalid("amends", "Một hướng dẫn chuyên môn không thể vừa thay thế vừa sửa đổi cùng một văn bản.")
		}
	}
	return &details{number, title, guideline.Kind(in.Kind), issued, effective, in.Replaces, in.Amends}, nil
}

type guidelineBody struct {
	Guideline GuidelineDTO `json:"guideline"`
}

func guidelineResponse(g *ent.Guideline, err error) (*body[guidelineBody], error) {
	if err != nil {
		return nil, err
	}
	return &body[guidelineBody]{guidelineBody{toGuidelineDTO(g)}}, nil
}

func (f *Feature) create(ctx context.Context, actor int64, in *body[SaveInput]) (*body[guidelineBody], error) {
	d, err := in.Body.parse()
	if err != nil {
		return nil, err
	}
	return guidelineResponse(db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Guideline, error) {
		g, err := tx.Guideline.Create().
			SetDocumentNumber(d.number).
			SetTitle(d.title).
			SetKind(d.kind).
			SetIssuedOn(d.issued).
			SetIssuedYear(d.issued.Year()).
			SetEffectiveOn(d.effective).
			SetCreatedBy(actor).
			Save(ctx)
		if err != nil {
			return nil, duplicateNumber(err)
		}
		if err := saveRelations(ctx, tx, g.ID, d); err != nil {
			return nil, err
		}
		return g, audit.By(actor, "guideline.created").On("guideline", g.ID).Record(ctx, tx.Client())
	}))
}

type updateInput struct {
	IDInput
	Body SaveInput
}

func (f *Feature) update(ctx context.Context, actor int64, in *updateInput) (*body[guidelineBody], error) {
	id := in.ID
	d, err := in.Body.parse()
	if err != nil {
		return nil, err
	}
	if slices.Contains(d.replaces, id) {
		return nil, invalid("replaces", "Một hướng dẫn chuyên môn không thể tự thay thế chính nó.")
	}
	if slices.Contains(d.amends, id) {
		return nil, invalid("amends", "Một hướng dẫn chuyên môn không thể tự sửa đổi chính nó.")
	}
	return guidelineResponse(db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Guideline, error) {
		g, err := tx.Guideline.UpdateOneID(id).
			SetDocumentNumber(d.number).
			SetTitle(d.title).
			SetKind(d.kind).
			SetIssuedOn(d.issued).
			SetIssuedYear(d.issued.Year()).
			SetEffectiveOn(d.effective).
			Save(ctx)
		if err != nil {
			return nil, duplicateNumber(err)
		}
		if _, err := tx.GuidelineRelation.Delete().Where(guidelinerelation.GuidelineIDEQ(id)).Exec(ctx); err != nil {
			return nil, err
		}
		if err := saveRelations(ctx, tx, id, d); err != nil {
			return nil, err
		}
		return g, audit.By(actor, "guideline.updated").On("guideline", id).Record(ctx, tx.Client())
	}))
}

// duplicateNumber: two admins may add the same decree at once, so the database has the last word.
func duplicateNumber(err error) error {
	if sqlgraph.IsUniqueConstraintError(err) {
		return invalid("document_number", "Văn bản này đã được thêm cho năm đó.")
	}
	return err
}

func saveRelations(ctx context.Context, tx *ent.Tx, id int64, d *details) error {
	var rows []*ent.GuidelineRelationCreate
	add := func(field string, kind guidelinerelation.Kind, targets []int64) error {
		found, err := tx.Guideline.Query().Where(guideline.IDIn(targets...)).Count(ctx)
		if err != nil {
			return err
		}
		if found != len(targets) {
			return invalid(field, "Một trong các hướng dẫn chuyên môn này không còn tồn tại.")
		}
		for _, target := range targets {
			rows = append(rows, tx.GuidelineRelation.Create().SetGuidelineID(id).SetTargetID(target).SetKind(kind))
		}
		return nil
	}
	if err := add("replaces", guidelinerelation.KindReplaces, d.replaces); err != nil {
		return err
	}
	if err := add("amends", guidelinerelation.KindAmends, d.amends); err != nil {
		return err
	}
	return tx.GuidelineRelation.CreateBulk(rows...).Exec(ctx)
}

// destroy is for guidelines added by mistake. One with a draft or a published past is kept: discard the draft or
// archive it instead.
func (f *Feature) destroy(ctx context.Context, actor, id int64) error {
	var files []*ent.GuidelineFile
	err := db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		g, err := tx.Guideline.Query().Where(guideline.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		inUse, err := tx.GuidelineRevision.Query().
			Where(guidelinerevision.GuidelineIDEQ(id), guidelinerevision.StatusNEQ(guidelinerevision.StatusDiscarded)).
			Exist(ctx)
		if err != nil {
			return err
		}
		if inUse {
			return huma.Error409Conflict(g.DocumentNumber + " đã có bản nháp hoặc đã được ban hành nên không thể xóa.")
		}
		named, err := tx.GuidelineRelation.Query().Where(guidelinerelation.TargetIDEQ(id)).Exist(ctx)
		if err != nil {
			return err
		}
		if named {
			return huma.Error409Conflict(fmt.Sprintf("Một hướng dẫn chuyên môn khác đang thay thế hoặc sửa đổi %s. Hãy sửa văn bản đó trước.", g.DocumentNumber))
		}

		if _, err := tx.GuidelineRevision.Delete().Where(guidelinerevision.GuidelineIDEQ(id)).Exec(ctx); err != nil {
			return err
		}
		if files, err = tx.GuidelineFile.Query().Where(guidelinefile.GuidelineIDEQ(id)).All(ctx); err != nil {
			return err
		}
		if _, err := tx.GuidelineFile.Delete().Where(guidelinefile.GuidelineIDEQ(id)).Exec(ctx); err != nil {
			return err
		}
		if err := tx.Guideline.DeleteOne(g).Exec(ctx); err != nil {
			return err
		}
		return audit.By(actor, "guideline.deleted").On("guideline", id).
			With(map[string]any{"document_number": g.DocumentNumber}).Record(ctx, tx.Client())
	})
	if err != nil {
		return err
	}
	for _, file := range files {
		// The guideline is gone either way; a PDF left behind is only wasted space.
		if err := f.Files.Delete(ctx, fileKey(file.Sha256)); err != nil {
			slog.ErrorContext(ctx, "guideline file could not be deleted", "sha256", file.Sha256, "err", err)
		}
	}
	return nil
}
