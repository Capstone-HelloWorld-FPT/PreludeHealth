use laravel::db::seeder;
use laravel::model::create;

use crate::models::Account;

#[seeder(default, without_events)]
pub async fn database() -> laravel::Result<()> {
    create!(Account::factory() {
        first_name: "Test",
        last_name: "User",
        email: "test@example.com",
    })
    .await?;

    Ok(())
}
