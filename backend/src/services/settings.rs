//! Reading the clinic's numbers where a missing one shouldn't stop the work.

use crate::port::settings::Settings;
use crate::services::refusal::Refusal;

/// The number in force, or `None` while nobody has saved one. For reminders and other side effects only: a number that
/// decides whether something is allowed must refuse instead, so read that one from the port.
pub async fn number_if_set(key: &str) -> laravel::Result<Option<i64>> {
    match laravel::resolve::<dyn Settings>().await?.number(key).await {
        Ok(number) => Ok(Some(number)),
        Err(error)
            if error
                .downcast_ref::<Refusal>()
                .is_some_and(|it| it.code == "setting_missing") =>
        {
            Ok(None)
        }
        Err(error) => Err(error),
    }
}
