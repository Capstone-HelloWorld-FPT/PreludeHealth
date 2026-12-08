use laravel::db::{AnyTransaction, col};

// Staff register patients who may have no email, so an account needs an email or a phone number...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("accounts", |table| {
            table.string("email").nullable().change();
            table.string("phone").length(15).nullable().unique();
            table.check(
                "accounts_email_or_phone_check",
                col("email").is_not_null() | col("phone").is_not_null(),
            );
        })
        .await
}
