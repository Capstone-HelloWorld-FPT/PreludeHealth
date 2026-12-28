use app::models::{Account, Notification, TestMessage};
use app::port::notices::{Notice, Notices};
use app::services::jwt;
use app::services::notices::UnsafeInbox;
use app::testing;
use laravel::db;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::uuid7;
use laravel::testing::prelude::*;
use serde_json::Value;

async fn person() -> laravel::Result<(i64, String)> {
    let account = Account::factory().create().await?;

    Ok((account.id, jwt::issue_tokens(&account, None).await?.access_token))
}

fn notice(title: &str) -> Notice {
    Notice {
        kind: "roadmap.approved",
        title: title.to_owned(),
        body: "Mở ứng dụng để xem.".to_owned(),
    }
}

async fn list(app: &Application, token: &str, query: &str) -> Value {
    app.get(format!("/api/me/notifications{query}"))
        .token(token)
        .await
        .assert_ok()
        .json()
}

fn titles(page: &Value) -> Vec<&str> {
    let notifications = page["notifications"].as_array().unwrap();

    notifications.iter().map(|one| one["title"].as_str().unwrap()).collect()
}

#[laravel::test]
async fn people_see_only_their_own_notifications(app: Application) -> laravel::Result<()> {
    let ((me, my_token), (other, other_token)) = (person().await?, person().await?);
    let notices = app.resolve::<dyn Notices>().await;
    notices.notify(me, notice("Của tôi")).await?;
    notices.notify(other, notice("Của người khác")).await?;
    create!(Notification {
        account_id: me,
        kind: "episode.closing",
        title: "Ghi lại một SMS",
        body: "",
        channel: "sms",
    })
    .await?;

    app.get("/api/me/notifications").await.assert_unauthorized();
    let mine = list(&app, &my_token, "").await;
    assert_eq!(titles(&mine), ["Của tôi"]);
    assert_eq!(mine["unread_count"], 1);

    let url = format!(
        "/api/me/notifications/{}/read",
        mine["notifications"][0]["id"].as_str().unwrap()
    );
    app.put(&url).await.assert_unauthorized();
    app.put(&url).token(&other_token).await.assert_not_found();
    app.put(format!("/api/me/notifications/{}/read", uuid7()))
        .token(&my_token)
        .await
        .assert_not_found();
    assert_eq!(list(&app, &my_token, "").await["unread_count"], 1);

    app.put(&url).token(&my_token).await.assert_no_content();
    let first = list(&app, &my_token, "").await;
    assert_eq!(first["unread_count"], 0);
    // Reading it again keeps when it was first read...
    app.travel(1.minute());
    app.put(&url).token(&my_token).await.assert_no_content();
    assert_eq!(list(&app, &my_token, "").await, first);

    Ok(())
}

#[laravel::test]
async fn long_lists_come_in_pages_newest_first(app: Application) -> laravel::Result<()> {
    let (me, token) = person().await?;
    let notices = app.resolve::<dyn Notices>().await;
    for title in ["1", "2", "3"] {
        notices.notify(me, notice(title)).await?;
        app.travel(1.minute());
    }

    let first = list(&app, &token, "?limit=2").await;
    assert_eq!(titles(&first), ["3", "2"]);
    let cursor = first["next_cursor"].as_str().unwrap();
    let last = list(&app, &token, &format!("?limit=2&cursor={cursor}")).await;
    assert_eq!(titles(&last), ["1"]);
    assert_eq!(last["next_cursor"], json!(null));
    assert_eq!(last["unread_count"], 3);

    Ok(())
}

#[laravel::test]
async fn nothing_is_sent_when_the_change_is_undone(app: Application) -> laravel::Result<()> {
    let (me, _) = person().await?;
    let notices = app.resolve::<dyn Notices>().await;

    let undone: laravel::Result<()> = db::transaction(async |_| {
        notices.notify(me, notice("Chưa xảy ra")).await?;
        notices.send_sms("0901234567", "Chưa xảy ra").await?;
        Err(laravel::abort(409))
    })
    .await;
    assert!(undone.is_err());
    assert_eq!(Notification::query().count().await?, 0);
    assert_eq!(TestMessage::query().count().await?, 0);

    db::transaction(async |_| {
        notices.send_sms("0901234567", "Đã xảy ra").await?;
        assert_eq!(TestMessage::query().count().await?, 0);
        Ok(())
    })
    .await?;
    assert_eq!(TestMessage::query().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn an_sms_that_fails_never_breaks_the_change(app: Application) -> laravel::Result<()> {
    let (me, _) = person().await?;
    db::query!("ALTER TABLE test_messages ADD CONSTRAINT provider_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;
    let notices = app.resolve::<dyn Notices>().await;

    db::transaction(async |_| {
        notices.notify(me, notice("Vẫn lưu")).await?;
        notices.send_sms("0901234567", "Hỏng").await
    })
    .await?;

    assert_eq!(Notification::query().count().await?, 1);
    assert_eq!(TestMessage::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn the_test_inbox_shows_messages_for_a_day(app: Application) -> laravel::Result<()> {
    let notices = app.resolve::<dyn Notices>().await;
    let inbox = async || app.get("/api/test-messages").await.assert_ok().json();

    notices.send_sms("0901234567", "Mã xác nhận: 123456").await?;
    app.travel(1.hour());
    notices.send_sms("0907654321", "Mã xác nhận: 654321").await?;
    let shown = inbox().await;
    assert_eq!(shown["messages"][0]["phone"], "0907654321");
    assert_eq!(shown["messages"][1]["text"], "Mã xác nhận: 123456");

    app.travel(23.hours());
    notices.send_sms("0901234567", "Mới").await?;
    let texts: Vec<Value> = inbox().await["messages"]
        .as_array()
        .unwrap()
        .iter()
        .map(|message| message["text"].clone())
        .collect();
    assert_eq!(texts, [json!("Mới"), json!("Mã xác nhận: 654321")]);

    Ok(())
}

fn app_without_a_provider() -> Application {
    testing::configure().with_env("SMS_DRIVER", "").create()
}

#[laravel::test(app = app_without_a_provider)]
async fn without_the_inbox_nobody_can_read_messages(app: Application) -> laravel::Result<()> {
    app.resolve::<dyn Notices>()
        .await
        .send_sms("0901234567", "Mã xác nhận: 123456")
        .await?;

    app.get("/api/test-messages").await.assert_not_found();
    assert_eq!(TestMessage::query().count().await?, 0);

    Ok(())
}

/// Set up without the test database, which only `testing` may use.
fn app_in(environment: &str, sms_driver: &str) -> Application {
    app::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            ("APP_ENV", environment),
            ("JWT_SECRET", "test-jwt-secret-key-for-prelude-health-tests"),
            ("CACHE_STORE", "memory"),
            ("QUEUE_CONNECTION", "sync"),
            ("SESSION_DRIVER", "memory"),
            ("SMS_DRIVER", sms_driver),
        ])
        .create()
}

#[laravel::test]
async fn the_test_inbox_stops_a_real_clinic_from_starting() {
    // A misspelt name must not open everyone's codes either...
    for environment in ["production", "prodution"] {
        let error = app_in(environment, "inbox").boot().await.unwrap_err();
        assert!(error.to_string().contains(&UnsafeInbox.to_string()), "{error}");
    }
    app_in("production", "").boot().await.unwrap();
    app_in("staging", "inbox").boot().await.unwrap();
}
