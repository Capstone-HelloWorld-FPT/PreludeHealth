package api_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestNobodyChangesPermissionsTheyDoNotHold(t *testing.T) {
	a := newApp(t)
	_, root := a.signUp(superAdmin)
	managerID, manager := a.signUp("manager@example.test")
	all := a.role(root, "everything", "*")
	own := a.role(root, "manager", "roles.*", "accounts.*", "patients.view")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", managerID), root, M{"role_id": own}).want(201)

	rolePermissions := fmt.Sprintf("/api/roles/%d/permissions", own)
	accountPermissions := fmt.Sprintf("/api/accounts/%d/permissions", managerID)
	for _, node := range []string{"*", "patients.*", "audit_logs.view"} {
		a.send("POST", rolePermissions, manager, M{"node": node}).want(403)
		a.send("POST", accountPermissions, manager, M{"node": node}).want(403)
	}
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", managerID), manager, M{"role_id": all}).want(403)
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", own), manager, M{"parent_role_id": all}).want(403)

	// Removing a denial, or outranking it, gives access too...
	deny := a.send("POST", accountPermissions, root, M{"node": "audit_logs.view", "allowed": false}).want(201).get("permission.id")
	a.send("DELETE", fmt.Sprintf("%s/%v", accountPermissions, deny), manager, nil).want(403)
	a.send("PATCH", fmt.Sprintf("/api/roles/%d", all), manager, M{"weight": 0}).want(403)
	a.send("GET", "/api/audit-logs", manager, nil).want(403)

	// They still manage what they do hold.
	a.send("POST", rolePermissions, manager, M{"node": "patients.view", "allowed": true}).want(201)
}

func TestSettingTheSameGrantAtOnceKeepsOneRow(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	role := a.role(root, "clinic")
	expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			// The same scope, whatever the order of its keys...
			scope := M{"clinic_id": "1", "room": "2"}
			a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": role, "context": scope}).want(201)
			a.send("POST", fmt.Sprintf("/api/roles/%d/permissions", role), root,
				M{"node": "patients.view", "context": scope, "allowed": i%2 == 0, "expires_at": expiry}).want(201)
		})
	}
	wg.Wait()

	ctx := context.Background()
	if n := a.db.AccountRole.Query().CountX(ctx); n != 1 {
		t.Errorf("%d assignments", n)
	}
	if n := a.db.PermissionNode.Query().CountX(ctx); n != 1 {
		t.Errorf("%d nodes", n)
	}
	// Setting it again without an expiry clears the old one.
	a.send("POST", fmt.Sprintf("/api/roles/%d/permissions", role), root,
		M{"node": "patients.view", "context": M{"clinic_id": "1", "room": "2"}}).want(201)
	if node := a.db.PermissionNode.Query().OnlyX(ctx); node.ExpiresAt != nil || !node.Allowed {
		t.Errorf("got %v", node)
	}
}

func TestRolesAreDeletedWithEverythingThatNamesThem(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	parent, child := a.role(root, "parent", "patients.view"), a.role(root, "child")
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", child), root, M{"parent_role_id": parent}).want(201)
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", parent), root, M{"parent_role_id": child}).want(422)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": parent}).want(201)

	a.send("DELETE", fmt.Sprintf("/api/roles/%d", parent), root, nil).want(204)

	ctx := context.Background()
	if n := a.db.PermissionNode.Query().CountX(ctx) + a.db.AccountRole.Query().CountX(ctx) + a.db.RoleParent.Query().CountX(ctx); n != 0 {
		t.Errorf("%d rows still name the role", n)
	}
}

func TestMissingRolesAndAccountsAreNotFound(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	role := a.role(root, "nurse")
	a.send("POST", "/api/roles/999999/permissions", root, M{"node": "*"}).want(404)
	a.send("POST", "/api/roles/999999/parents", root, M{"parent_role_id": role}).want(404)
	a.send("POST", fmt.Sprintf("/api/roles/%d/parents", role), root, M{"parent_role_id": 999999}).want(404)
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": 999999}).want(404)
	a.send("POST", "/api/accounts/999999/roles", root, M{"role_id": role}).want(404)
	a.send("POST", "/api/accounts/999999/permissions", root, M{"node": "*"}).want(404)
}

func TestManagementResponsesNameWhatTheyList(t *testing.T) {
	a := newApp(t)
	id, root := a.signUp(superAdmin)
	role := a.role(root, "nurse", "patients.view")
	a.send("POST", fmt.Sprintf("/api/accounts/%d/roles", id), root, M{"role_id": role}).want(201)

	listed := a.send("GET", "/api/roles", root, nil).want(200).get("roles").([]any)
	if nurse := listed[0].(M); nurse["name"] != "nurse" || len(nurse["permissions"].([]any)) != 1 {
		t.Errorf("got %v", nurse)
	}
	listed = a.send("GET", "/api/accounts", root, nil).want(200).get("accounts").([]any)
	if acc := listed[0].(M); acc["is_super_admin"] != true || acc["roles"].([]any)[0].(M)["label"] != "nurse" {
		t.Errorf("got %v", acc)
	}
	res := a.send("GET", fmt.Sprintf("/api/accounts/%d/permissions", id), root, nil).want(200)
	if res.get("roles").([]any)[0].(M)["role"].(M)["name"] != "nurse" || len(res.get("direct_permissions").([]any)) != 0 {
		t.Errorf("got %s", res.Body)
	}
	log := a.send("GET", "/api/audit-logs", root, nil).want(200).get("logs").([]any)[0].(M)
	if log["action"] != "account.role_assigned" || log["target"] != "An Nguyen" || log["actor"].(M)["email"] != superAdmin {
		t.Errorf("got %v", log)
	}
}

func TestAccessLogsCannotBeChanged(t *testing.T) {
	a := newApp(t)
	a.signUp("an@example.test")
	for _, statement := range []string{
		"UPDATE access_logs SET action = 'nothing'", "DELETE FROM access_logs", "TRUNCATE access_logs",
	} {
		if _, err := a.sql.Exec(statement); err == nil {
			t.Errorf("%s was accepted", statement)
		}
	}
}
