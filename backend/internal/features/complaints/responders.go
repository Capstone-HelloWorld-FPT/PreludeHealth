package complaints

import (
	"context"
	"slices"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (f *Feature) secondApprovers(ctx context.Context, db *ent.Client) ([]int64, error) {
	approvers, err := f.HolderIDs(ctx, db, rbac.ComplaintsHeadAnswer)
	if err != nil {
		return nil, err
	}
	heads, err := f.HolderIDs(ctx, db, rbac.ComplaintsClinicalAnswer)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(approvers, func(id int64) bool { return slices.Contains(heads, id) }), nil
}

func isParty(accountID int64, filed *ent.Complaint) bool {
	about := filed.Edges.Patient
	isSubject := about != nil && care.Or0(about.AccountID) == accountID
	return isSubject || care.Or0(filed.SenderAccountID) == accountID
}

func needsLetter(filed *ent.Complaint, approvers []int64) bool {
	isLeft := slices.ContainsFunc(approvers, func(id int64) bool { return !isParty(id, filed) })
	return filed.IsAboutHead && !isLeft
}

func answeringRole(filed *ent.Complaint, isLetterNeeded bool) string {
	isByLetter := isLetterNeeded
	if filed.Status == complaint.StatusAnswered {
		isByLetter = filed.Answer == nil
	}
	switch {
	case isByLetter:
		return "nobody"
	case filed.IsAboutHead:
		return "second_approver"
	case filed.Category == complaint.CategoryClinical:
		return "head"
	default:
		return "admin"
	}
}

func (f *Feature) staffAmong(ctx context.Context, db *ent.Client, filed *ent.Complaint, ids []int64) ([]int64, error) {
	var heads []int64
	if filed.IsAboutHead {
		var err error
		if heads, err = f.HolderIDs(ctx, db, rbac.ComplaintsClinicalAnswer); err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(ids, func(id int64) bool { return isParty(id, filed) || slices.Contains(heads, id) }), nil
}

func (f *Feature) respondersOf(ctx context.Context, db *ent.Client, filed *ent.Complaint) ([]int64, error) {
	var ids []int64
	var err error
	switch {
	case filed.IsAboutHead:
		ids, err = f.secondApprovers(ctx, db)
	case filed.Category == complaint.CategoryClinical:
		ids, err = f.HolderIDs(ctx, db, rbac.ComplaintsClinicalAnswer)
	default:
		ids, err = f.HolderIDs(ctx, db, rbac.ComplaintsManage)
	}
	if err != nil {
		return nil, err
	}
	return f.staffAmong(ctx, db, filed, ids)
}

func (f *Feature) tellStaff(
	ctx context.Context, db *ent.Client, filed *ent.Complaint, news care.Notice, alsoAnyOf ...rbac.Permission,
) error {
	responders, err := f.respondersOf(ctx, db, filed)
	if err != nil {
		return err
	}
	followers, err := f.HolderIDs(ctx, db, alsoAnyOf...)
	if err != nil {
		return err
	}
	followers, err = f.staffAmong(ctx, db, filed, followers)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, news, slices.Concat(responders, followers)...)
}

func activeAccounts(ctx context.Context, db *ent.Client, ids []int64) (map[int64]bool, error) {
	found, err := db.Account.Query().Where(account.IDIn(ids...), account.StatusEQ(account.StatusActive)).IDs(ctx)
	if err != nil {
		return nil, err
	}
	active := make(map[int64]bool, len(found))
	for _, id := range found {
		active[id] = true
	}
	return active, nil
}
