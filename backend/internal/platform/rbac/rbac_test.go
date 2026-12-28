package rbac

import (
	"testing"
	"time"
)

func TestWildcardAndPrecedence(t *testing.T) {
	now := time.Now()
	grants := []Grant{
		{Pattern: Everything, Allowed: true, Source: FromRole("ops", 10), Scope: Global()},
		{Pattern: Pattern("patients.*"), Allowed: false, Source: FromRole("ops", 10), Scope: Global()},
		{Pattern: Pattern(PatientsView), Allowed: true, Source: FromRole("ops", 10), Scope: Global()},
	}
	if !Resolve(grants, PatientsView, Global(), now).Allowed {
		t.Fatal("exact allow must beat shallower wildcard deny")
	}
	if Resolve(grants, PatientsRecordsView, Global(), now).Allowed {
		t.Fatal("patients.* deny must beat * allow")
	}
	if !Resolve(grants, RolesView, Global(), now).Allowed {
		t.Fatal("* allow should cover roles.view")
	}
}

func TestDirectDenyBeatsRoleAllow(t *testing.T) {
	now := time.Now()
	grants := []Grant{
		{Pattern: Pattern("roles.*"), Allowed: true, Source: FromRole("manager", 50), Scope: Global()},
		{Pattern: Pattern(RolesDelete), Allowed: false, Source: Source{Type: SourceDirectAccount}, Scope: Global()},
	}
	if Resolve(grants, RolesDelete, Global(), now).Allowed {
		t.Fatal("direct account deny must beat role allow")
	}
	if !Resolve(grants, RolesView, Global(), now).Allowed {
		t.Fatal("unaffected role permission should remain allowed")
	}
}

func TestScopedAndExpiringGrant(t *testing.T) {
	now := time.Now()
	past := now.Add(-time.Minute)
	future := now.Add(time.Hour)
	grants := []Grant{
		{Pattern: Pattern(PatientsView), Allowed: true, Source: FromRole("staff", 20), Scope: Scope{"clinic_id": "2"}, ExpiresAt: &future},
		{Pattern: Pattern(RolesView), Allowed: true, Source: FromRole("staff", 20), Scope: Global(), ExpiresAt: &past},
	}

	if !Resolve(grants, PatientsView, Scope{"clinic_id": "2"}, now).Allowed {
		t.Fatal("matching scope should be allowed")
	}
	if Resolve(grants, PatientsView, Scope{"clinic_id": "3"}, now).Allowed {
		t.Fatal("non-matching scope must be denied")
	}
	if Resolve(grants, RolesView, Global(), now).Allowed {
		t.Fatal("expired grant must be denied")
	}
}
