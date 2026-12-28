//! BE-04: who acts as the head of the department.

use async_trait::async_trait;

use super::Canned;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Head {
    pub account_id: i64,
    /// The head this account stands in for, which the log must name.
    pub acting_for_id: Option<i64>,
}

#[async_trait]
pub trait Heads: Send + Sync {
    /// The head, or the delegate while a delegation runs. `None` locks what only a head may do.
    /// Whoever compares it with the signed-in account must also check that the session is at work.
    async fn current(&self) -> laravel::Result<Option<Head>>;

    /// The doctor who approves what the head asks for themselves. `None` when nobody can: then the head may
    /// approve it alone, but must give a reason.
    async fn second_approver(&self) -> laravel::Result<Option<i64>>;
}

/// Nobody is head until a test says so.
#[derive(Default)]
pub struct FakeHeads {
    pub current: Canned<Option<Head>>,
    pub second_approver: Canned<Option<i64>>,
}

#[async_trait]
impl Heads for FakeHeads {
    async fn current(&self) -> laravel::Result<Option<Head>> {
        Ok(self.current.get())
    }

    async fn second_approver(&self) -> laravel::Result<Option<i64>> {
        Ok(self.second_approver.get())
    }
}
