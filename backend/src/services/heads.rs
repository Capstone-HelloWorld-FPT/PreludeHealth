//! Who acts as the department head, and who approves what the head asks for themselves.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::db;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;

use crate::models::{
    Account, AccountRole, AccountStatus, DelegationKind, Doctor, HeadDelegation, PracticeRegistration, Role,
};
use crate::port::heads::{Head, Heads};
use crate::port::notices::{Notice, Notices};
use crate::services::audit::Entry;

/// From this many days away, the head needs a written approval before anyone may stand in.
pub const LONG_ABSENCE_DAYS: i32 = 90;
const REMINDER_DAYS: [i32; 3] = [15, LONG_ABSENCE_DAYS, 180];
const MIN_MONTHS_PRACTISING: i64 = 36;
const REHABILITATION: &str = "phục hồi chức năng";

/// Asks the database every time, so a delegation that ends or is revoked stops counting at once.
pub struct ClinicHeads;

#[singleton(as = dyn Heads)]
async fn heads() -> laravel::Result<ClinicHeads> {
    Ok(ClinicHeads)
}

#[async_trait]
impl Heads for ClinicHeads {
    async fn current(&self) -> laravel::Result<Option<Head>> {
        if let Some(delegation) = running(DelegationKind::Head).await? {
            return Ok(Some(Head {
                account_id: delegation.delegate_doctor_id,
                acting_for_id: Some(delegation.head_doctor_id),
            }));
        }

        Ok(flagged().await?.map(|doctor| Head {
            account_id: doctor.account_id,
            acting_for_id: None,
        }))
    }

    async fn second_approver(&self) -> laravel::Result<Option<i64>> {
        let Some(delegation) = running(DelegationKind::SecondApprover).await? else {
            return Ok(None);
        };
        let head = self.current().await?;

        // Standing in for the head, they would approve their own requests...
        Ok(Some(delegation.delegate_doctor_id).filter(|id| head.is_none_or(|head| head.account_id != *id)))
    }
}

/// The doctor who holds the head's flag, even while somebody stands in for them.
pub async fn flagged() -> laravel::Result<Option<Doctor>> {
    let Some(doctor) = Doctor::first_where(Doctor::is_department_head.eq(true)).await? else {
        return Ok(None);
    };

    Ok(is_active(doctor.account_id).await?.then_some(doctor))
}

/// The head the account is, or stands in for, right now.
pub async fn acting(account_id: i64) -> laravel::Result<Option<Head>> {
    let head = laravel::resolve::<dyn Heads>().await?.current().await?;

    Ok(head.filter(|head| head.account_id == account_id))
}

/// Today in Vietnam, where the clinic is.
pub fn today() -> laravel::Result<Date> {
    Ok(laravel::now().in_tz("Asia/Ho_Chi_Minh")?.date())
}

/// Whether the doctor may be the head: full time, licensed for rehabilitation and practising for 36 months.
pub async fn may_be_head(doctor: &Doctor) -> laravel::Result<bool> {
    Ok(doctor.employment_type == "full_time" && may_stand_in(doctor).await?)
}

/// Whether the doctor may stand in for the head or approve for them: as the head, but full time or not.
pub async fn may_stand_in(doctor: &Doctor) -> laravel::Result<bool> {
    let account_id = doctor.account_id;
    let today = today()?;
    let since = today.saturating_sub(MIN_MONTHS_PRACTISING.months());
    let registrations = PracticeRegistration::query()
        .filter(
            PracticeRegistration::account_id.eq(account_id)
                & PracticeRegistration::status.eq("completed")
                & PracticeRegistration::ended_at.is_null(),
        )
        .get()
        .await?;
    let licensed = registrations.iter().any(|registration| {
        registration.practice_scope.to_lowercase().contains(REHABILITATION)
            && registration.license_expires_on.is_none_or(|last_day| last_day >= today)
            && registration.practising_since.is_some_and(|start| start <= since)
    });

    Ok(licensed && is_active(account_id).await?)
}

async fn is_active(account_id: i64) -> laravel::Result<bool> {
    Account::query()
        .filter(Account::id.eq(account_id) & Account::status.eq(AccountStatus::Active))
        .exists()
        .await
}

async fn running(kind: DelegationKind) -> laravel::Result<Option<HeadDelegation>> {
    let today = today()?;
    let delegation = HeadDelegation::query()
        .filter(
            HeadDelegation::kind.eq(kind)
                & HeadDelegation::revoked_at.is_null()
                & HeadDelegation::starts_on.le(today)
                & (HeadDelegation::ends_on.is_null() | HeadDelegation::ends_on.ge(today)),
        )
        .first()
        .await?;

    match delegation {
        Some(delegation) if is_active(delegation.delegate_doctor_id).await? => Ok(Some(delegation)),
        _ => Ok(None),
    }
}

/// How long the head is away around `starts_on`, counting delegations that follow each other as one absence, so
/// two of 60 days don't get around the 90-day rule.
pub async fn absence(head_id: i64, starts_on: Date, ends_on: Date) -> laravel::Result<(Date, Date)> {
    let mut spans = vec![(starts_on, ends_on)];
    for delegation in HeadDelegation::query()
        .filter(HeadDelegation::head_doctor_id.eq(head_id) & HeadDelegation::kind.eq(DelegationKind::Head))
        .get()
        .await?
    {
        let revoked_on = match delegation.revoked_at {
            Some(at) => at.in_tz("Asia/Ho_Chi_Minh")?.date(),
            None => Date::MAX,
        };
        let last_day = delegation.ends_on.unwrap_or(Date::MAX).min(revoked_on);
        if last_day >= delegation.starts_on {
            spans.push((delegation.starts_on, last_day));
        }
    }

    Ok(merge_around(spans, starts_on))
}

fn merge_around(mut spans: Vec<(Date, Date)>, day: Date) -> (Date, Date) {
    spans.sort_unstable();
    let mut absence = (day, day);
    let mut run: Option<(Date, Date)> = None;

    for (start, end) in spans {
        run = Some(match run {
            Some((first, last)) if days_between(last, start) <= 1 => (first, last.max(end)),
            _ => (start, end),
        });
        if let Some((first, last)) = run.filter(|(first, last)| *first <= day && day <= *last) {
            absence = (first, last);
        }
    }

    absence
}

/// How many days an absence lasts, its first and last day included.
pub fn length((first, last): (Date, Date)) -> i32 {
    days_between(first, last) + 1
}

fn days_between(from: Date, to: Date) -> i32 {
    (to - from).get_days()
}

/// Reminds the head, their delegate and the administrators on the 15th, 90th and 180th day away.
///
/// shortcut: a day on which the scheduler doesn't run loses its reminder, until BE-40 catches up missed runs.
pub async fn remind_about_absence() -> laravel::Result<()> {
    let Some(delegation) = running(DelegationKind::Head).await? else {
        return Ok(());
    };
    let today = today()?;
    let (first, _) = absence(delegation.head_doctor_id, today, today).await?;
    let days = length((first, today));
    if !REMINDER_DAYS.contains(&days) {
        return Ok(());
    }

    let mut recipients = administrators().await?;
    recipients.extend([delegation.head_doctor_id, delegation.delegate_doctor_id]);
    recipients.sort_unstable();
    recipients.dedup();

    let notices = laravel::resolve::<dyn Notices>().await?;
    for account_id in recipients {
        let notice = Notice {
            kind: "head_delegation.absence",
            title: format!("Trưởng khoa đã vắng {days} ngày"),
            body: what_to_do(days).to_owned(),
        };
        notices.notify(account_id, notice).await?;
    }

    Ok(())
}

/// The clinic does all of this outside the system.
fn what_to_do(days_away: i32) -> &'static str {
    match days_away {
        ..LONG_ABSENCE_DAYS => "Phòng khám phải thông báo cho cơ quan cấp giấy phép hoạt động.",
        LONG_ABSENCE_DAYS..180 => "Phải có văn bản chấp thuận của cơ quan cấp giấy phép hoạt động.",
        _ => "Vắng quá 180 ngày thì phải làm thủ tục đổi người chịu trách nhiệm chuyên môn.",
    }
}

/// Logs each delegation that ran out, once, however long the scheduler was down.
pub async fn log_expired() -> laravel::Result<()> {
    let today = today()?;
    let expired = db::query!(
        "SELECT id FROM head_delegations WHERE ends_on < {today} AND revoked_at IS NULL AND NOT EXISTS ( \
           SELECT 1 FROM access_logs WHERE entity_type = 'head_delegation' \
           AND entity_id = head_delegations.id::text AND action = 'head_delegation.expired')"
    )
    .select_as::<(Uuid,)>()
    .await?;
    for (id,) in expired {
        Entry::by_system("system", "head_delegation.expired")
            .entity("head_delegation", id)
            .record()
            .await?;
    }

    Ok(())
}

async fn administrators() -> laravel::Result<Vec<i64>> {
    let Some(role) = Role::first_where(Role::name.eq(Role::ADMIN)).await? else {
        return Ok(Vec::new());
    };
    let memberships = AccountRole::query()
        .filter(AccountRole::role_id.eq(role.id))
        .get()
        .await?;

    Ok(memberships
        .into_iter()
        .filter(AccountRole::is_active)
        .map(|membership| membership.account_id)
        .collect())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn day(month: i8, day: i8) -> Date {
        Date::constant(2027, month, day)
    }

    #[test]
    fn delegations_that_follow_each_other_are_one_absence() {
        let spans = vec![(day(3, 2), day(4, 30)), (day(1, 1), day(3, 1)), (day(6, 1), day(6, 10))];

        assert_eq!(merge_around(spans.clone(), day(1, 1)), (day(1, 1), day(4, 30)));
        assert_eq!(length(merge_around(spans.clone(), day(3, 2))), 120);
        assert_eq!(merge_around(spans, day(6, 1)), (day(6, 1), day(6, 10)));
    }
}
