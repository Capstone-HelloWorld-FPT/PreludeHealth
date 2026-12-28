use std::str::FromStr;

use laravel::config::Section;
use laravel::config::app::Environment;

#[derive(Clone, Section)]
pub struct SmsConfig {
    #[env("SMS_DRIVER", default = SmsDriver::None)]
    pub driver: SmsDriver,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum SmsDriver {
    /// No provider is chosen yet, so nothing is sent.
    None,
    /// Keeps messages for `GET /api/test-messages`, which anyone may read. Only for made-up data.
    Inbox,
}

impl FromStr for SmsDriver {
    type Err = &'static str;

    fn from_str(name: &str) -> Result<Self, Self::Err> {
        match name {
            "" => Ok(Self::None),
            "inbox" => Ok(Self::Inbox),
            _ => Err("the only driver so far is `inbox`"),
        }
    }
}

impl SmsConfig {
    pub fn uses_inbox(&self) -> bool {
        self.driver == SmsDriver::Inbox
    }

    /// Whoever reads the inbox reads other people's codes, so a misspelt environment counts as a real clinic.
    pub fn is_safe_in(&self, environment: &Environment) -> bool {
        !self.uses_inbox()
            || matches!(
                environment,
                Environment::Local | Environment::Testing | Environment::Staging
            )
    }
}
