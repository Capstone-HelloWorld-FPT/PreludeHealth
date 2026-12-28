//! Keeps `port/contract/` true: the files parse and refer to each other correctly, their examples fit their types, and
//! what they call `live` is what the application really serves.

use std::collections::{BTreeMap, BTreeSet};
use std::path::Path;
use std::{env, fs};

use app::models::{Account, Doctor, PermissionNode, PracticeRegistration, SubjectType};
use app::port::notices::{Notice, Notices};
use app::services::permissions::NodePattern;
use app::services::{heads, jwt};
use app::testing;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::prelude::*;
use laravel::time::civil::Date;
use serde_json::Value;

const METHODS: [&str; 5] = ["get", "post", "put", "patch", "delete"];

type Contract = BTreeMap<String, Value>;

struct Operation<'a> {
    file: &'a str,
    method: String,
    path: &'a str,
    spec: &'a Value,
}

fn read(relative: &str) -> String {
    fs::read_to_string(Path::new(env!("CARGO_MANIFEST_DIR")).join(relative)).unwrap()
}

fn contract() -> Contract {
    fs::read_dir(Path::new(env!("CARGO_MANIFEST_DIR")).join("port/contract"))
        .unwrap()
        .map(|entry| entry.unwrap())
        .map(|entry| {
            let name = entry.file_name().into_string().unwrap();
            let file = serde_json::from_str(&fs::read_to_string(entry.path()).unwrap());

            (name.clone(), file.unwrap_or_else(|error| panic!("{name}: {error}")))
        })
        .collect()
}

fn operations(contract: &Contract) -> Vec<Operation<'_>> {
    contract
        .iter()
        .flat_map(|(file, document)| {
            document["paths"]
                .as_object()
                .unwrap()
                .iter()
                .flat_map(move |(path, methods)| {
                    methods
                        .as_object()
                        .unwrap()
                        .iter()
                        .map(move |(method, spec)| Operation {
                            file,
                            method: method.to_uppercase(),
                            path,
                            spec,
                        })
                })
        })
        .collect()
}

/// Follows a `$ref` to another place in the same file or in `shared.json`.
fn follow<'a>(contract: &'a Contract, file: &'a str, reference: &str) -> Option<(&'a str, &'a Value)> {
    let (target, pointer) = reference.split_once('#')?;
    let (name, document) = contract.get_key_value(if target.is_empty() { file } else { target })?;

    Some((name, document.pointer(pointer)?))
}

/// Why `value` doesn't fit `schema`, for the few keywords the contract uses.
fn mismatch(contract: &Contract, file: &str, schema: &Value, value: &Value) -> Option<String> {
    if let Some(reference) = schema["$ref"].as_str() {
        let (file, schema) = follow(contract, file, reference)?;
        return mismatch(contract, file, schema, value);
    }
    if let Some(options) = schema["anyOf"].as_array() {
        let problems: Option<Vec<String>> = options
            .iter()
            .map(|option| mismatch(contract, file, option, value))
            .collect();
        return problems.map(|problems| problems.join(" or "));
    }
    if schema["enum"]
        .as_array()
        .is_some_and(|allowed| !allowed.contains(value))
    {
        return Some(format!("{value} isn't one of {}", schema["enum"]));
    }

    let kind = match value {
        Value::Null => "null",
        Value::Bool(_) => "boolean",
        Value::Number(number) if number.is_f64() => "number",
        Value::Number(_) => "integer",
        Value::String(_) => "string",
        Value::Array(_) => "array",
        Value::Object(_) => "object",
    };
    let types: Vec<&str> = match &schema["type"] {
        Value::String(one) => vec![one],
        Value::Array(many) => many.iter().filter_map(Value::as_str).collect(),
        _ => return None,
    };
    let fits = types.contains(&kind) || (kind == "integer" && types.contains(&"number"));
    if !fits {
        return Some(format!("{value} is {kind}, not {types:?}"));
    }

    match value {
        Value::Array(items) => items
            .iter()
            .find_map(|item| mismatch(contract, file, &schema["items"], item)),
        Value::Object(fields) => object_mismatch(contract, file, schema, fields),
        _ => None,
    }
}

fn object_mismatch(
    contract: &Contract,
    file: &str,
    schema: &Value,
    fields: &serde_json::Map<String, Value>,
) -> Option<String> {
    let known = schema["properties"].as_object()?;
    let required = schema["required"].as_array().into_iter().flatten();

    required
        .filter_map(Value::as_str)
        .find(|name| !fields.contains_key(*name))
        .map(|name| format!("{name} is missing"))
        .or_else(|| {
            fields.iter().find_map(|(name, value)| match known.get(name) {
                Some(schema) => mismatch(contract, file, schema, value).map(|problem| format!("{name}: {problem}")),
                None => Some(format!("{name} isn't in the contract")),
            })
        })
}

/// The example a schema describes, built the way `port/mock/server.mjs` does, without what a client may leave out.
fn sample(contract: &Contract, file: &str, schema: &Value) -> Value {
    if let Some(example) = schema["examples"].get(0) {
        return example.clone();
    }
    if let Some((file, schema)) = schema["$ref"]
        .as_str()
        .and_then(|reference| follow(contract, file, reference))
    {
        return sample(contract, file, schema);
    }
    if let Some(first) = schema["enum"].get(0) {
        return first.clone();
    }

    match schema["type"].as_str() {
        Some("object") => schema["required"]
            .as_array()
            .into_iter()
            .flatten()
            .filter_map(Value::as_str)
            .map(|name| (name.to_owned(), sample(contract, file, &schema["properties"][name])))
            .collect(),
        Some("boolean") => json!(true),
        Some("integer") => json!(1),
        _ => Value::Null,
    }
}

/// Calls `visit` with every object inside `node`.
fn walk<'a>(node: &'a Value, visit: &mut impl FnMut(&'a Value)) {
    match node {
        Value::Object(fields) => {
            visit(node);
            fields.values().for_each(|field| walk(field, visit));
        }
        Value::Array(items) => items.iter().for_each(|item| walk(item, visit)),
        _ => {}
    }
}

fn ticket_marks(tasks: &str) -> BTreeMap<&str, char> {
    tasks
        .lines()
        .filter_map(|line| {
            let (mark, rest) = line.strip_prefix("- [")?.split_once("] `")?;

            Some((rest.split_once('`')?.0, mark.chars().next()?))
        })
        .collect()
}

#[test]
fn every_reference_and_example_is_right() {
    let contract = contract();
    let mut problems = Vec::new();
    let mut schemas = BTreeSet::new();

    for (file, document) in &contract {
        for name in document["components"]["schemas"].as_object().unwrap().keys() {
            // The mock merges the files into one document, where a second schema would replace the first...
            if !schemas.insert(name) {
                problems.push(format!("{file}: the schema {name} is also in another file"));
            }
        }
        walk(document, &mut |node| {
            if let Some(reference) = node["$ref"].as_str()
                && follow(&contract, file, reference).is_none()
            {
                problems.push(format!("{file}: {reference} doesn't exist"));
            }
            for example in node["examples"].as_array().into_iter().flatten() {
                if let Some(problem) = mismatch(&contract, file, node, example) {
                    problems.push(format!("{file}: example {problem}"));
                }
            }
        });
    }

    assert!(problems.is_empty(), "\n{}", problems.join("\n"));
}

#[test]
fn every_operation_is_described_once_and_belongs_to_a_ticket() {
    let (contract, tasks) = (contract(), read(".spec/tasks.md"));
    let tickets = ticket_marks(&tasks);
    let (mut seen, mut ids, mut problems) = (BTreeSet::new(), BTreeSet::new(), Vec::new());

    for Operation {
        file,
        method,
        path,
        spec,
    } in operations(&contract)
    {
        let mut wrong = |problem: &str| problems.push(format!("{file}: {method} {path}: {problem}"));
        let ticket = spec["x-ticket"].as_str().unwrap_or_default();

        if !METHODS.contains(&method.to_lowercase().as_str()) || !seen.insert((method.clone(), path)) {
            wrong("described twice, or not a method");
        }
        if !ids.insert(spec["operationId"].as_str()) {
            wrong("operationId is missing or used twice");
        }
        if spec["x-roles"].as_array().is_none_or(Vec::is_empty) {
            wrong("x-roles must say who may call it");
        }
        if method == "PUT" && spec["responses"]["201"].is_object() {
            wrong("a repeated PUT must answer like the first, so it can't answer 201");
        }
        match (spec["x-status"].as_str(), tickets.get(ticket)) {
            (_, None) => wrong("x-ticket isn't in tasks.md"),
            (Some("mock"), Some('x')) => wrong("its ticket is closed, so it must be `live`"),
            (Some("live" | "mock"), _) => {}
            _ => wrong("x-status must be `live` or `mock`"),
        }
    }

    assert!(problems.is_empty(), "\n{}", problems.join("\n"));
}

#[test]
fn live_operations_are_the_routes_the_application_serves() {
    let (app, contract) = (testing::create(), contract());
    let served: BTreeSet<(String, String)> = app
        .routes()
        .iter()
        .filter(|route| route.uri.starts_with("/api/"))
        .flat_map(|route| route.methods.iter().map(|method| (method.clone(), route.uri.clone())))
        .filter(|(method, uri)| METHODS.contains(&method.to_lowercase().as_str()) && !uri.contains("{*"))
        .collect();
    let live: BTreeSet<(String, String)> = operations(&contract)
        .into_iter()
        .filter(|operation| operation.spec["x-status"] == "live")
        .map(|operation| (operation.method, operation.path.to_owned()))
        .collect();

    assert!(!served.is_empty());
    let undescribed: Vec<_> = served.difference(&live).collect();
    let missing: Vec<_> = live.difference(&served).collect();
    assert!(
        undescribed.is_empty(),
        "served but not `live` in the contract: {undescribed:?}"
    );
    assert!(missing.is_empty(), "`live` in the contract but not served: {missing:?}");
}

/// What reception and administrators must never receive: table 3.2 of the SRS gives them no clinical data.
#[test]
fn reception_and_administrators_get_no_clinical_data() {
    const CLINICAL: [&str; 13] = [
        "barthel",
        "citations",
        "diagnosis",
        "dose",
        "fim",
        "findings",
        "handover_note",
        "precheck_severity",
        "results",
        "severity",
        "symptom_codes",
        "verdict",
        "vitals",
    ];
    let contract = contract();
    let mut problems = Vec::new();

    for Operation {
        file,
        method,
        path,
        spec,
    } in operations(&contract)
    {
        let roles = spec["x-roles"].as_array().unwrap();
        if !roles.iter().any(|role| role == "receptionist" || role == "admin") {
            continue;
        }
        let mut names = BTreeSet::new();
        for (_, response) in spec["responses"].as_object().unwrap() {
            field_names(
                &contract,
                file,
                &response["content"]["application/json"]["schema"],
                &mut names,
            );
        }
        let leaked: Vec<_> = CLINICAL.iter().filter(|name| names.contains(**name)).collect();
        if !leaked.is_empty() {
            problems.push(format!("{method} {path} returns {leaked:?}"));
        }
    }

    assert!(problems.is_empty(), "\n{}", problems.join("\n"));
}

fn field_names<'a>(contract: &'a Contract, file: &'a str, schema: &'a Value, names: &mut BTreeSet<&'a str>) {
    walk(schema, &mut |node| {
        for (name, field) in node["properties"].as_object().into_iter().flatten() {
            if names.insert(name) {
                field_names(contract, file, field, names);
            }
        }
        if let Some((file, schema)) = node["$ref"]
            .as_str()
            .and_then(|reference| follow(contract, file, reference))
        {
            field_names(contract, file, schema, names);
        }
    });
}

/// Sends the request the contract describes and checks the status and the shape of what comes back.
struct Client<'a> {
    app: &'a Application,
    contract: &'a Contract,
    file: &'a str,
    token: String,
}

impl Client<'_> {
    async fn call(&self, method: &str, path: &str, ids: &[i64], overrides: Value) -> Value {
        let mut url = String::new();
        let mut ids = ids.iter();
        for segment in path.split('/').skip(1) {
            let segment = if segment.starts_with('{') {
                ids.next().unwrap().to_string()
            } else {
                segment.to_owned()
            };
            url = format!("{url}/{segment}");
        }
        let spec = &self.contract[self.file]["paths"][path][method.to_lowercase()];
        let request = match method {
            "GET" => self.app.get(url),
            "POST" => self.app.post(url),
            "PUT" => self.app.put(url),
            "PATCH" => self.app.patch(url),
            _ => self.app.delete(url),
        };
        let request = request.token(&self.token);

        let schema = &spec["requestBody"]["content"]["application/json"]["schema"];
        let response = if schema.is_object() {
            let mut body = sample(self.contract, self.file, schema);
            for (name, value) in overrides.as_object().into_iter().flatten() {
                body[name] = value.clone();
            }
            request.json(&body).await
        } else {
            request.await
        };

        let (status, expected) = spec["responses"]
            .as_object()
            .and_then(|responses| responses.iter().find(|(status, _)| status.as_str() < "400"))
            .unwrap_or_else(|| panic!("{method} {path} isn't in the contract"));
        assert_eq!(
            response.status().as_str(),
            status,
            "{method} {path}: {}",
            response.text()
        );
        let Some(media) = expected["content"].get("application/json") else {
            return Value::Null;
        };
        let answer = response.json();
        let problem = mismatch(self.contract, self.file, &media["schema"], &answer);
        assert_eq!(problem, None, "{method} {path}");

        answer
    }
}

async fn admin() -> laravel::Result<(Account, String)> {
    let admin = create!(Account::factory() {
        email: "an@example.test",
        password: "mat-khau-thu-1"
    })
    .await?;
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

/// With the next three tests this covers every live operation, except those that need object storage, Google, a refresh
/// cookie or a code sent by email. Revoking a delegation, which answers with no content, is in `department_head.rs`,
/// and marking a notification as read in `notifications.rs`.
#[laravel::test]
async fn signing_in_works_as_the_contract_says(app: Application) -> laravel::Result<()> {
    let contract = contract();
    let (_, token) = admin().await?;
    let client = Client {
        app: &app,
        contract: &contract,
        file: "accounts.json",
        token,
    };
    let none = || json!({});

    client
        .call(
            "POST",
            "/api/auth/register",
            &[],
            json!({ "email": "new@example.test" }),
        )
        .await;
    client.call("POST", "/api/auth/verify-email/resend", &[], none()).await;
    client.call("POST", "/api/auth/session", &[], none()).await;
    client.call("POST", "/api/auth/login", &[], none()).await;
    client.call("GET", "/api/auth/me", &[], none()).await;
    client.call("POST", "/api/auth/complete-profile", &[], none()).await;
    client.call("PATCH", "/api/profile", &[], none()).await;
    client.call("DELETE", "/api/profile/avatar", &[], none()).await;
    client.call("DELETE", "/api/auth/session", &[], none()).await;
    client.call("POST", "/api/auth/logout", &[], none()).await;

    Ok(())
}

#[laravel::test]
async fn managing_permissions_works_as_the_contract_says(app: Application) -> laravel::Result<()> {
    let contract = contract();
    let (admin, token) = admin().await?;
    let client = Client {
        app: &app,
        contract: &contract,
        file: "accounts.json",
        token,
    };
    let none = || json!({});

    let created = client.call("POST", "/api/roles", &[], none()).await;
    let role = created["role"]["id"].as_i64().unwrap();
    let parent = client.call("POST", "/api/roles", &[], json!({ "name": "staff" })).await["role"]["id"]
        .as_i64()
        .unwrap();
    client.call("PATCH", "/api/roles/{role}", &[role], none()).await;
    let link = client
        .call(
            "POST",
            "/api/roles/{role}/parents",
            &[role],
            json!({ "parent_role_id": parent }),
        )
        .await;
    let role_node = client
        .call("POST", "/api/roles/{role}/permissions", &[role], none())
        .await;
    let own_node = client
        .call("POST", "/api/accounts/{account}/permissions", &[admin.id], none())
        .await;
    let membership = client
        .call(
            "POST",
            "/api/accounts/{account}/roles",
            &[admin.id],
            json!({ "role_id": role }),
        )
        .await;

    // With one of everything in place, the lists have no empty arrays to hide a wrong shape...
    for path in [
        "/api/permissions/catalog",
        "/api/audit-logs",
        "/api/roles",
        "/api/accounts",
        "/api/me/roles",
    ] {
        client.call("GET", path, &[], none()).await;
    }
    client.call("GET", "/api/roles/{role}", &[role], none()).await;
    client
        .call("GET", "/api/accounts/{account}/permissions", &[admin.id], none())
        .await;

    for (path, ids) in [
        (
            "/api/accounts/{account}/roles/{account_role}",
            vec![admin.id, id_in(&membership)],
        ),
        (
            "/api/accounts/{account}/permissions/{permission_node}",
            vec![admin.id, id_in(&own_node)],
        ),
        (
            "/api/roles/{role}/permissions/{permission_node}",
            vec![role, id_in(&role_node)],
        ),
        ("/api/roles/{role}/parents/{role_parent}", vec![role, id_in(&link)]),
        ("/api/roles/{role}", vec![role]),
    ] {
        client.call("DELETE", path, &ids, none()).await;
    }

    Ok(())
}

#[laravel::test]
async fn choosing_the_head_works_as_the_contract_says(app: Application) -> laravel::Result<()> {
    let contract = contract();
    let (_, token) = admin().await?;
    let client = Client {
        app: &app,
        contract: &contract,
        file: "clinic.json",
        token,
    };
    let mut doctors = Vec::new();
    for _ in 0..2 {
        let account_id = Account::factory().create().await?.id;
        create!(Doctor { account_id }).await?;
        create!(PracticeRegistration {
            account_id,
            version_no: 1,
            license_no: "CCHN-0001",
            practice_scope: "Phục hồi chức năng",
            practising_since: Date::constant(2015, 6, 1),
            status: "completed",
        })
        .await?;
        doctors.push(account_id);
    }

    client
        .call("PUT", "/api/department-head", &[], json!({ "doctor_id": doctors[0] }))
        .await;
    let delegation = json!({ "delegate_id": doctors[1], "kind": "second_approver", "starts_on": heads::today()? });
    client.call("POST", "/api/head-delegations", &[], delegation).await;
    client.call("GET", "/api/head-delegations", &[], json!({})).await;

    Ok(())
}

#[laravel::test]
async fn reading_messages_works_as_the_contract_says(app: Application) -> laravel::Result<()> {
    let contract = contract();
    let (account, token) = admin().await?;
    let client = Client {
        app: &app,
        contract: &contract,
        file: "notifications.json",
        token,
    };
    let notices = app.resolve::<dyn Notices>().await;
    let notice = Notice {
        kind: "roadmap.approved",
        title: "Có lộ trình mới".to_owned(),
        body: "Mở ứng dụng để xem.".to_owned(),
    };
    notices.notify(account.id, notice).await?;
    notices.send_sms("0901234567", "Mã xác nhận: 123456").await?;

    client.call("GET", "/api/me/notifications", &[], json!({})).await;
    client.call("GET", "/api/test-messages", &[], json!({})).await;

    Ok(())
}

/// The id in an envelope such as `{"role": {"id": 1}}`.
fn id_in(answer: &Value) -> i64 {
    let record = answer
        .as_object()
        .and_then(|envelope| envelope.values().next())
        .unwrap();

    record["id"].as_i64().unwrap()
}

#[test]
fn the_shape_check_notices_mistakes() {
    let contract = Contract::from([(
        "a.json".to_owned(),
        json!({ "components": { "schemas": { "Id": { "type": "integer" } } } }),
    )]);
    let schema = json!({
        "type": "object",
        "required": ["id"],
        "properties": {
            "id": { "$ref": "#/components/schemas/Id" },
            "name": { "anyOf": [{ "type": "string" }, { "type": "null" }] },
            "tags": { "type": "array", "items": { "enum": ["a", "b"] } },
        },
    });
    let problem = |value: Value| mismatch(&contract, "a.json", &schema, &value);

    assert_eq!(problem(json!({ "id": 1, "name": null, "tags": ["a"] })), None);
    for wrong in [
        json!({ "name": "x" }),
        json!({ "id": "1" }),
        json!({ "id": 1, "name": 2 }),
        json!({ "id": 1, "tags": ["c"] }),
        json!({ "id": 1, "extra": true }),
    ] {
        assert!(problem(wrong.clone()).is_some(), "accepted {wrong}");
    }
}
