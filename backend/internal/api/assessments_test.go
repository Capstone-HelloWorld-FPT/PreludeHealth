package api_test

import (
	"testing"

	"preludehealth/backend/ent/accesslog"
)

func TestAnOrderIsLoggedWithItsKind(t *testing.T) {
	p := newApp(t).treat()
	p.approved(p.technique("Tập ngồi"))
	for _, kind := range []string{"assessment", "therapy"} {
		order := p.order(kind)
		entry := p.db.AccessLog.Query().
			Where(accesslog.ActionEQ("therapy_order.created"), accesslog.EntityIDEQ(order.String())).OnlyX(ctx)
		p.check(entry.Metadata["kind"] == kind, "the log doesn't say what was ordered")
	}
}
