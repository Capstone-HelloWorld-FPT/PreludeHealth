//! BE-04: who acts as the head of the department.

use async_trait::async_trait;
use laravel::container::singleton;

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
    async fn current(&self) -> laravel::Result<Option<Head>>;

    /// The doctor who approves what the head asks for themselves.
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

#[singleton(as = dyn Heads)]
async fn heads() -> laravel::Result<FakeHeads> {
    super::fake("heads")
}
