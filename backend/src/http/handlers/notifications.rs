use laravel::http::NoContent;
use laravel::model::update;
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, Notification};

#[laravel::query]
pub struct Page {
    #[default = 20]
    #[validate(min_value(1), max_value(100))]
    limit: u64,
}

pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(page): Query<Page>,
) -> laravel::Result<Json<Value>> {
    let unread_count = Notification::query()
        .filter(Notification::in_app_of(account.id) & Notification::read_at.is_null())
        .count()
        .await?;
    let page = Notification::query()
        .filter(Notification::in_app_of(account.id))
        .order_by(Notification::created_at.desc())
        .order_by(Notification::id.desc())
        .cursor_paginate(page.limit)
        .await?;
    let next_cursor = page.next_cursor();
    let notifications: Vec<Value> = page
        .into_items()
        .into_iter()
        .map(|notification| {
            json!({
                "id": notification.id,
                "type": notification.kind,
                "title": notification.title,
                "body": notification.body,
                "read_at": notification.read_at,
                "created_at": notification.created_at,
            })
        })
        .collect();

    Ok(Json(json!({
        "notifications": notifications,
        "unread_count": unread_count,
        "next_cursor": next_cursor,
    })))
}

pub async fn read(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<NoContent> {
    let mut notification = Notification::query()
        .filter(Notification::in_app_of(account.id) & Notification::id.eq(id))
        .first_or_fail()
        .await?;
    if notification.read_at.is_none() {
        update!(notification {
            read_at: laravel::now()
        })
        .await?;
    }

    Ok(NoContent)
}
