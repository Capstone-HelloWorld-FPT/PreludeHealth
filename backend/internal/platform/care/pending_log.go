package care

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/pendinglogentry"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
)

func (c *Clinic) WritePendingLog(ctx context.Context) error {
	if err := c.InTx(ctx, func(db *ent.Client) error { return c.reportLogIsDown(ctx, db) }); err != nil {
		return err
	}
	for {
		var isWritten bool
		err := c.InTx(ctx, func(db *ent.Client) (err error) {
			isWritten, err = audit.WriteOldestPending(ctx, db)
			return err
		})
		if err != nil || !isWritten {
			return err
		}
	}
}

func (c *Clinic) reportLogIsDown(ctx context.Context, db *ent.Client) error {
	isKnown, err := db.PendingLogEntry.Query().Where(pendinglogentry.IsReported(true)).Exist(ctx)
	if err != nil {
		return err
	}
	fresh, err := db.PendingLogEntry.Update().Where(pendinglogentry.IsReported(false)).SetIsReported(true).Save(ctx)
	if err != nil || fresh == 0 || isKnown {
		return err
	}
	return c.TellHolders(ctx, db, Notice{
		Type: "audit_log.down", Title: "Nhật ký hoạt động đang lỗi",
		Body: "Một số thao tác khẩn cấp đang chờ được ghi vào nhật ký. Hãy kiểm tra hệ thống.",
	}, rbac.AuditLogsView)
}
