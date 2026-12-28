use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Account, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_drafts;

#[laravel::input]
#[validate(authorize(GuidelinePolicy::edit))]
pub struct UpdateBlankPages {
    #[serde(default)]
    #[validate(max_items(500))]
    pub blank_pages: Vec<i32>,
}

pub async fn update(
    Authenticated(_account): Authenticated<Account>,
    revision: GuidelineRevision,
    Valid(input): Valid<UpdateBlankPages>,
) -> laravel::Result<Json<Value>> {
    let blank_pages = guideline_drafts::update_blank_pages(&revision, input.blank_pages).await?;

    Ok(Json(json!({ "blank_pages": blank_pages })))
}
