use app::models::{Account, AccountRole, PermissionNode, Role, RoleParent, SubjectType};
use app::services::jwt;
use app::services::permissions::{self, NodePattern, Permission, PermissionContext};
use app::testing;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::prelude::*;

/// An ordinary admin: a `*` grant in the database, unlike a super admin from `SUPER_ADMINS`.
async fn make_admin() -> laravel::Result<(Account, String)> {
    let admin = Account::factory().create().await?;
    create!(PermissionNode {
        subject_type: SubjectType::Account,
        subject_id: admin.id,
        node: NodePattern::everything(),
        allowed: true,
    })
    .await?;

    let token = jwt::issue_tokens(&admin, None).await?.access_token;
    Ok((admin, token))
}

#[laravel::test]
async fn guests_and_accounts_without_permissions_cannot_access_permission_endpoints(
    app: Application,
) -> laravel::Result<()> {
    app.get("/api/permissions/catalog").await.assert_unauthorized();
    app.get("/api/roles").await.assert_unauthorized();
    app.get("/api/accounts").await.assert_unauthorized();

    let regular = Account::factory().create().await?;
    let token = jwt::issue_tokens(&regular, None).await?.access_token;

    app.get("/api/permissions/catalog")
        .token(&token)
        .await
        .assert_forbidden();

    app.get("/api/roles").token(&token).await.assert_forbidden();
    app.get("/api/accounts").token(&token).await.assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn authorized_admin_can_view_permission_catalog(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;

    app.get("/api/permissions/catalog")
        .token(&token)
        .await
        .assert_ok()
        .assert_json_path("super_wildcard", "*")
        .assert_json_path("modules.0.key", "accounts");

    Ok(())
}

#[laravel::test]
async fn invalid_permission_nodes_and_role_cycles_are_rejected(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;
    let staff = Role::factory().create().await?;
    let doctor = Role::factory().create().await?;

    let invalid_node = app
        .post(format!("/api/roles/{}/permissions", staff.id))
        .token(&token)
        .json(json!({
            "node": "nonexistent.permission",
            "allowed": true,
        }))
        .await;
    invalid_node.assert_unprocessable();
    assert!(invalid_node.json()["errors"]["node"].is_array());

    app.post(format!("/api/roles/{}/parents", doctor.id))
        .token(&token)
        .json(json!({ "parent_role_id": staff.id }))
        .await
        .assert_created();

    let cycle_res = app
        .post(format!("/api/roles/{}/parents", staff.id))
        .token(&token)
        .json(json!({ "parent_role_id": doctor.id }))
        .await;
    cycle_res.assert_unprocessable();
    assert!(cycle_res.json()["errors"]["parent_role_id"].is_array());

    Ok(())
}

#[laravel::test]
async fn admin_can_manage_roles_and_inherit_permissions(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;

    let base_res = app
        .post("/api/roles")
        .token(&token)
        .json(json!({
            "name": "staff",
            "display_name": "Nhân viên",
            "weight": 10,
        }))
        .await;
    base_res.assert_created();
    let staff_id = base_res.json()["role"]["id"].as_i64().unwrap_or_default();

    let doctor_res = app
        .post("/api/roles")
        .token(&token)
        .json(json!({
            "name": "senior_doctor",
            "display_name": "Bác sĩ",
            "weight": 50,
        }))
        .await;
    doctor_res.assert_created();
    let doctor_id = doctor_res.json()["role"]["id"].as_i64().unwrap_or_default();

    app.post(format!("/api/roles/{staff_id}/permissions"))
        .token(&token)
        .json(json!({ "node": "patients.view", "allowed": true }))
        .await
        .assert_created();

    app.post(format!("/api/roles/{doctor_id}/parents"))
        .token(&token)
        .json(json!({ "parent_role_id": staff_id }))
        .await
        .assert_created();

    let target = Account::factory().create().await?;
    app.post(format!("/api/accounts/{}/roles", target.id))
        .token(&token)
        .json(json!({ "role_id": doctor_id }))
        .await
        .assert_created();

    assert!(
        target
            .has_permission(Permission::PatientsView, &PermissionContext::global())
            .await?
    );
    assert!(
        !target
            .has_permission(Permission::PatientsRecordsExport, &PermissionContext::global())
            .await?
    );

    app.patch(format!("/api/roles/{doctor_id}"))
        .token(&token)
        .json(json!({ "display_name": "Bác sĩ chuyên khoa", "weight": 60 }))
        .await
        .assert_ok()
        .assert_json_path("role.weight", 60);

    app.delete(format!("/api/roles/{doctor_id}"))
        .token(&token)
        .await
        .assert_no_content();

    // Cache is invalidated immediately after role deletion.
    assert!(
        !target
            .has_permission(Permission::PatientsView, &PermissionContext::global())
            .await?
    );

    Ok(())
}

#[laravel::test]
async fn direct_account_override_beats_role_wildcard_and_exposes_effective_decisions(
    app: Application,
) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;
    let target = Account::factory().create().await?;

    let role = Role::factory().create().await?;
    create!(PermissionNode {
        subject_type: SubjectType::Role,
        subject_id: role.id,
        node: NodePattern::new("patients.*"),
        allowed: true,
    })
    .await?;

    create!(AccountRole {
        account_id: target.id,
        role_id: role.id,
    })
    .await?;

    // Before override: target can both view and export patient records via patients.*.
    assert!(
        target
            .has_permission(Permission::PatientsView, &PermissionContext::global())
            .await?
    );
    assert!(
        target
            .has_permission(Permission::PatientsRecordsExport, &PermissionContext::global())
            .await?
    );

    // Add individual explicit deny override on target account for patients.records.export.
    let override_res = app
        .post(format!("/api/accounts/{}/permissions", target.id))
        .token(&token)
        .json(json!({
            "node": "patients.records.export",
            "allowed": false,
        }))
        .await;
    override_res.assert_created();
    let node_id = override_res.json()["permission"]["id"].as_i64().unwrap_or_default();

    assert!(
        target
            .has_permission(Permission::PatientsView, &PermissionContext::global())
            .await?
    );
    assert!(
        !target
            .has_permission(Permission::PatientsRecordsExport, &PermissionContext::global())
            .await?
    );

    // Inspecting /api/accounts/{target}/permissions returns roles, direct overrides, and effective decisions.
    let summary = app
        .get(format!("/api/accounts/{}/permissions", target.id))
        .token(&token)
        .await;
    summary.assert_ok();

    let body: serde_json::Value = summary.json();
    let decisions = body["effective_permissions"].as_array().cloned().unwrap_or_default();

    let export_decision = decisions.iter().find(|d| d["node"] == "patients.records.export");
    assert_eq!(export_decision.and_then(|d| d["allowed"].as_bool()), Some(false));
    assert_eq!(
        export_decision.and_then(|d| d["source"]["type"].as_str()),
        Some("direct_account")
    );

    let view_decision = decisions.iter().find(|d| d["node"] == "patients.view");
    assert_eq!(view_decision.and_then(|d| d["allowed"].as_bool()), Some(true));
    assert_eq!(view_decision.and_then(|d| d["source"]["type"].as_str()), Some("role"));

    // Removing the direct deny restores access from the role immediately.
    app.delete(format!("/api/accounts/{}/permissions/{node_id}", target.id))
        .token(&token)
        .await
        .assert_no_content();

    assert!(
        target
            .has_permission(Permission::PatientsRecordsExport, &PermissionContext::global())
            .await?
    );

    Ok(())
}

#[laravel::test]
async fn temporary_permissions_expire_automatically_even_when_cached(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;
    let target = Account::factory().create().await?;

    let expires_at = (laravel::now() + 1.hour()).timestamp();

    app.post(format!("/api/accounts/{}/permissions", target.id))
        .token(&token)
        .json(json!({
            "node": "patients.records.view",
            "allowed": true,
            "expires_at": expires_at,
        }))
        .await
        .assert_created();

    // Warm the cache and confirm access is allowed.
    assert!(permissions::check(&target, Permission::PatientsRecordsView, &PermissionContext::global()).await?);

    // Travel past expiration without clearing cache.
    app.travel(2.hours());

    assert!(!permissions::check(&target, Permission::PatientsRecordsView, &PermissionContext::global(),).await?);

    Ok(())
}

#[laravel::test]
async fn role_names_must_be_slugs_and_patch_keeps_unsent_fields(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;

    let invalid = app
        .post("/api/roles")
        .token(&token)
        .json(json!({ "name": "head nurse!", "display_name": "Head nurse" }))
        .await;
    invalid.assert_unprocessable();
    assert!(invalid.json()["errors"]["name"].is_array());

    let created = app
        .post("/api/roles")
        .token(&token)
        .json(json!({ "name": "Head_Nurse", "display_name": "Head nurse", "weight": 30 }))
        .await;
    created.assert_created().assert_json_path("role.name", "head_nurse");
    let role_id = created.json()["role"]["id"].as_i64().unwrap_or_default();

    app.patch(format!("/api/roles/{role_id}"))
        .token(&token)
        .json(json!({ "display_name": "Điều dưỡng trưởng" }))
        .await
        .assert_ok()
        .assert_json_path("role.display_name", "Điều dưỡng trưởng")
        .assert_json_path("role.weight", 30);

    Ok(())
}

#[laravel::test]
async fn role_assignments_are_unique_per_context_and_removed_one_at_a_time(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;
    let target = Account::factory().create().await?;
    let other = Account::factory().create().await?;
    let doctor = Role::factory().create().await?;
    create!(PermissionNode {
        subject_type: SubjectType::Role,
        subject_id: doctor.id,
        node: NodePattern::from(Permission::PatientsView),
        allowed: true,
    })
    .await?;

    let assign = |clinic_id: i64| {
        app.post(format!("/api/accounts/{}/roles", target.id))
            .token(&token)
            .json(json!({ "role_id": doctor.id, "context": { "clinic_id": clinic_id.to_string() } }))
    };
    let clinic_1 = assign(1).await;
    clinic_1.assert_created();
    assign(1).await.assert_created();
    assign(2).await.assert_created();

    let memberships = AccountRole::query()
        .filter(AccountRole::account_id.eq(target.id))
        .count()
        .await?;
    assert_eq!(memberships, 2);

    let clinic_1_id = clinic_1.json()["membership"]["id"].as_i64().unwrap_or_default();
    app.delete(format!("/api/accounts/{}/roles/{clinic_1_id}", other.id))
        .token(&token)
        .await
        .assert_not_found();
    app.delete(format!("/api/accounts/{}/roles/{clinic_1_id}", target.id))
        .token(&token)
        .await
        .assert_no_content();

    let in_clinic = |id: i64| PermissionContext::global().with("clinic_id", id);
    assert!(!target.has_permission(Permission::PatientsView, &in_clinic(1)).await?);
    assert!(target.has_permission(Permission::PatientsView, &in_clinic(2)).await?);

    Ok(())
}

#[laravel::test]
async fn parent_links_are_unique_per_context_and_detached_by_id(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;
    let staff = Role::factory().create().await?;
    let doctor = Role::factory().create().await?;
    let nurse = Role::factory().create().await?;

    let attach = || {
        app.post(format!("/api/roles/{}/parents", doctor.id))
            .token(&token)
            .json(json!({ "parent_role_id": staff.id }))
    };
    let link = attach().await;
    link.assert_created();
    attach().await.assert_created();

    let links = RoleParent::query()
        .filter(RoleParent::role_id.eq(doctor.id))
        .count()
        .await?;
    assert_eq!(links, 1);

    let link_id = link.json()["parent"]["id"].as_i64().unwrap_or_default();
    app.delete(format!("/api/roles/{}/parents/{link_id}", nurse.id))
        .token(&token)
        .await
        .assert_not_found();
    app.delete(format!("/api/roles/{}/parents/{link_id}", doctor.id))
        .token(&token)
        .await
        .assert_no_content();

    assert_eq!(RoleParent::query().count().await?, 0);

    Ok(())
}

const ROOT: &str = "root@prelude.test";

fn app_with_super_admin() -> Application {
    testing::configure()
        .with_env("SUPER_ADMINS", " Root@Prelude.test ,someone@else.test")
        .create()
}

async fn token_for(account: &Account) -> laravel::Result<String> {
    Ok(jwt::issue_tokens(account, None).await?.access_token)
}

#[laravel::test(app = app_with_super_admin)]
async fn super_admins_from_config_hold_every_permission_but_medical_records(app: Application) -> laravel::Result<()> {
    let root = create!(Account::factory() { email: ROOT }).await?;
    let token = token_for(&root).await?;

    app.get("/api/roles").token(&token).await.assert_ok();
    let global = PermissionContext::global();
    assert!(root.has_permission(Permission::AuditLogsView, &global).await?);
    assert!(!root.has_permission(Permission::PatientsRecordsView, &global).await?);

    let accounts = app.get("/api/accounts").token(&token).await.json();
    assert_eq!(accounts["accounts"][0]["is_super_admin"], true);

    let access = app
        .get(format!("/api/accounts/{}/permissions", root.id))
        .token(&token)
        .await
        .json();
    assert_eq!(access["account"]["is_super_admin"], true);
    assert_eq!(access["effective_permissions"][0]["source"]["type"], "super_admin");

    Ok(())
}

#[laravel::test(app = app_with_super_admin)]
async fn nobody_can_change_a_super_admins_access(app: Application) -> laravel::Result<()> {
    let root = create!(Account::factory() { email: ROOT }).await?;
    let (_admin, admin_token) = make_admin().await?;
    let role = Role::factory().create().await?;

    for token in [admin_token, token_for(&root).await?] {
        app.post(format!("/api/accounts/{}/permissions", root.id))
            .token(&token)
            .json(json!({ "node": "patients.view", "allowed": false }))
            .await
            .assert_forbidden();
        app.post(format!("/api/accounts/{}/roles", root.id))
            .token(&token)
            .json(json!({ "role_id": role.id }))
            .await
            .assert_forbidden();
    }

    // Without the permission to manage accounts, the answer doesn't reveal who is a super admin...
    let regular = Account::factory().create().await?;
    let denied = app
        .post(format!("/api/accounts/{}/roles", root.id))
        .token(&token_for(&regular).await?)
        .json(json!({ "role_id": role.id }))
        .await;
    denied.assert_forbidden();
    assert_eq!(
        denied.json()["message"],
        "You do not have permission to manage account roles."
    );

    Ok(())
}

#[laravel::test(app = app_with_super_admin)]
async fn an_unverified_account_with_a_listed_email_is_not_a_super_admin(app: Application) -> laravel::Result<()> {
    let squatter = create!(Account::factory().unverified() { email: ROOT }).await?;

    app.get("/api/roles")
        .token(&token_for(&squatter).await?)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn removing_an_email_from_super_admins_revokes_it(app: Application) -> laravel::Result<()> {
    let former = create!(Account::factory() { email: ROOT }).await?;

    app.get("/api/roles")
        .token(&token_for(&former).await?)
        .await
        .assert_forbidden();

    Ok(())
}

async fn default_role() -> laravel::Result<Role> {
    Role::query().filter(Role::name.eq(Role::DEFAULT)).first_or_fail().await
}

#[laravel::test]
async fn everyone_holds_the_default_role_which_cannot_be_deleted_or_assigned(app: Application) -> laravel::Result<()> {
    let (_admin, token) = make_admin().await?;
    let member = Account::factory().create().await?;
    let default = default_role().await?;
    let global = PermissionContext::global();

    assert!(!member.has_permission(Permission::PatientsView, &global).await?);

    app.post(format!("/api/roles/{}/permissions", default.id))
        .token(&token)
        .json(json!({ "node": "patients.view", "allowed": true }))
        .await
        .assert_created();
    assert!(member.has_permission(Permission::PatientsView, &global).await?);

    let roles = app.get("/api/roles").token(&token).await.json();
    let listed = roles["roles"]
        .as_array()
        .and_then(|roles| roles.iter().find(|role| role["name"] == Role::DEFAULT))
        .cloned()
        .unwrap_or_default();
    assert_eq!(listed["is_default"], true);

    app.delete(format!("/api/roles/{}", default.id))
        .token(&token)
        .await
        .assert_forbidden();
    app.post(format!("/api/accounts/{}/roles", member.id))
        .token(&token)
        .json(json!({ "role_id": default.id }))
        .await
        .assert_invalid(&["role_id"]);

    Ok(())
}

#[laravel::test]
async fn the_audit_log_lists_changes_newest_first_for_those_allowed(app: Application) -> laravel::Result<()> {
    let (admin, token) = make_admin().await?;
    let regular = Account::factory().create().await?;

    app.get("/api/audit-logs")
        .token(&jwt::issue_tokens(&regular, None).await?.access_token)
        .await
        .assert_forbidden();

    let role = app
        .post("/api/roles")
        .token(&token)
        .json(json!({ "name": "nurse", "display_name": "Điều dưỡng" }))
        .await
        .json();
    let role_id = role["role"]["id"].as_i64().unwrap_or_default();
    app.delete(format!("/api/roles/{role_id}"))
        .token(&token)
        .await
        .assert_no_content();

    let log = app.get("/api/audit-logs").token(&token).await.assert_ok().json();
    let entries = &log["entries"];
    assert_eq!(entries[0]["action"], "role.deleted");
    assert_eq!(entries[0]["target"]["label"], "nurse");
    assert_eq!(entries[1]["action"], "role.created");
    assert_eq!(entries[1]["actor"]["id"], admin.id);

    Ok(())
}
