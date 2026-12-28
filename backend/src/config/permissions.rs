use laravel::config::Section;

#[derive(Clone, Section)]
pub struct Permissions {
    /// Emails of the super admins. They hold every permission except those on
    /// patients, and nobody can change their access
    /// through the API. Read at startup, so removing an email revokes it on the next restart.
    #[env("SUPER_ADMINS", separator = ",")]
    pub super_admins: Vec<String>,
}

impl Permissions {
    pub fn lists(&self, email: &str) -> bool {
        let email = email.trim();
        self.super_admins
            .iter()
            .any(|admin| admin.trim().eq_ignore_ascii_case(email))
    }
}
