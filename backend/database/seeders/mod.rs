use laravel::db::seeder;
use laravel::model::create;

use crate::models::User;

#[seeder(default, without_events)]
pub async fn database() -> laravel::Result<()> {
    create!(User::factory() {
        first_name: "Test",
        last_name: "User",
        email: "test@example.com",
    })
    .await?;

    Ok(())
}
