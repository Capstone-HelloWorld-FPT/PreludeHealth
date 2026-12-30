package datarequests

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rest"
)

type ListMineInput struct {
	rest.Page
}

type ListInput struct {
	rest.Page
	Status    string `query:"status" enum:"received,in_progress,answered"`
	IsOverdue bool   `query:"is_overdue" doc:"Only those with a deadline behind them"`
}

func (f *Feature) listMine(ctx context.Context, acc *ent.Account, in *ListMineInput) (*rest.Body[dataRequestsBody], error) {
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	return f.page(ctx, v, in.Page, datarequest.RequesterAccountIDEQ(acc.ID))
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[dataRequestsBody], error) {
	if err := f.RequirePermission(ctx, acc, staffPermissions...); err != nil {
		return nil, err
	}
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	filters := []predicate.DataRequest{v.visible()}
	if in.Status != "" {
		filters = append(filters, datarequest.StatusEQ(datarequest.Status(in.Status)))
	}
	if in.IsOverdue {
		filters = append(filters, f.overdue())
	}
	if err := f.LogListView(ctx, acc, "data_requests"); err != nil {
		return nil, err
	}
	return f.page(ctx, v, in.Page, filters...)
}

func (f *Feature) overdue() predicate.DataRequest {
	today := f.Today()
	return datarequest.And(
		datarequest.StatusNEQ(datarequest.StatusAnswered),
		datarequest.Or(
			datarequest.And(datarequest.StatusEQ(datarequest.StatusReceived), datarequest.AckDueOnLT(today)),
			datarequest.And(datarequest.ExtendedDueOnIsNil(), datarequest.DueOnLT(today)),
			datarequest.ExtendedDueOnLT(today),
		),
	)
}

func (f *Feature) page(
	ctx context.Context, v viewer, asked rest.Page, filters ...predicate.DataRequest,
) (*rest.Body[dataRequestsBody], error) {
	query := f.DB.DataRequest.Query().Where(filters...).WithPatient(namedPatient).WithAccount().WithRepresentative().
		Order(ent.Desc(datarequest.FieldID)).Limit(asked.Limit + 1)
	if cursor, ok := asked.After(); ok {
		query.Where(datarequest.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(asked, rows, func(filed *ent.DataRequest) uuid.UUID { return filed.ID })
	out, err := f.toDTOs(ctx, v, rows)
	if err != nil {
		return nil, err
	}
	return rest.OK(dataRequestsBody{out, next})
}

func (f *Feature) show(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[dataRequestBody], error) {
	if err := f.RequirePermission(ctx, acc, staffPermissions...); err != nil {
		return nil, err
	}
	v, err := f.viewerOf(ctx, acc)
	if err != nil {
		return nil, err
	}
	filed, err := load(ctx, f.DB, datarequest.IDEQ(in.ID))
	if err != nil {
		return nil, err
	}
	doctors, err := f.mainDoctorsOf(ctx, f.DB, filed)
	if err != nil {
		return nil, err
	}
	seen := v.viewOf(filed, doctors)
	if seen == viewNone {
		return nil, f.refuse(ctx, acc, filed)
	}
	if seen == viewFull && !v.isRequester(filed) {
		entry := audit.By(acc.ID, "record.viewed")
		role := "staff"
		if v.isSuperAdmin {
			role = "super_admin"
		}
		entry.ActorRole = &role
		if err := f.record(ctx, f.DB, entry, filed); err != nil {
			return nil, err
		}
	}
	return f.respond(ctx, v, filed)
}
