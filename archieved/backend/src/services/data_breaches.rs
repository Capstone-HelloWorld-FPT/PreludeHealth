//! Leaks of personal data: who must be told, and by when (QC-47).

use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::Sometimes;

use crate::models::{Account, DataBreach};
use crate::port::notices::Notice;
use crate::services::audit::Entry;
use crate::services::permissions::Permission;
use crate::services::{client_requests, notify, permissions};

/// The authority and the patients must hear about it within this time.
const NOTIFY_HOURS: i64 = 72;
/// The authority must hear about an attack on the system within this time.
const ATTACK_HOURS: i64 = 24;

#[laravel::input(fills = DataBreach)]
#[validate(authenticated)]
pub struct NewBreach {
    #[fill(skip)]
    pub client_key: Uuid,
    pub detected_at: Timestamp,
    pub is_attack: bool,
    #[validate(required)]
    pub data_kinds: String,
    #[validate(min_value(0))]
    pub affected_count: Option<i32>,
    pub consequences: Option<String>,
    pub actions_taken: Option<String>,
}

#[laravel::input(fills = DataBreach)]
#[validate(authenticated)]
pub struct BreachProgress {
    #[validate(min_value(0))]
    pub affected_count: Sometimes<Option<i32>>,
    pub consequences: Sometimes<Option<String>>,
    pub actions_taken: Sometimes<Option<String>>,
    pub attack_reported_at: Sometimes<Option<Timestamp>>,
    pub authority_notified_at: Sometimes<Option<Timestamp>>,
    pub patients_notified_at: Sometimes<Option<Timestamp>>,
    pub resolved_at: Sometimes<Option<Timestamp>>,
    #[fill(column = "severity")]
    pub breach_level: Sometimes<Option<String>>,
}

impl BreachProgress {
    fn changed(&self) -> Vec<&'static str> {
        [
            ("affected_count", !self.affected_count.is_missing()),
            ("consequences", !self.consequences.is_missing()),
            ("actions_taken", !self.actions_taken.is_missing()),
            ("attack_reported_at", !self.attack_reported_at.is_missing()),
            ("authority_notified_at", !self.authority_notified_at.is_missing()),
            ("patients_notified_at", !self.patients_notified_at.is_missing()),
            ("resolved_at", !self.resolved_at.is_missing()),
            ("breach_level", !self.breach_level.is_missing()),
        ]
        .into_iter()
        .filter_map(|(name, is_sent)| is_sent.then_some(name))
        .collect()
    }
}

impl DataBreach {
    pub fn authority_due_at(&self) -> Timestamp {
        self.detected_at.plus(NOTIFY_HOURS.hours())
    }

    pub fn attack_due_at(&self) -> Option<Timestamp> {
        self.is_attack.then(|| self.detected_at.plus(ATTACK_HOURS.hours()))
    }

    /// How many reminders a deadline calls for by now: one when half its time is gone, another when it's over. The
    /// clock never stops for days off.
    fn reminders_due(&self, hours: i64) -> i16 {
        let now: Timestamp = laravel::now().into();
        let half = self.detected_at.plus((hours * 30).minutes());
        let end = self.detected_at.plus(hours.hours());

        i16::from(now >= half) + i16::from(now >= end)
    }
}

pub async fn record(account: &Account, role: &str, input: NewBreach) -> laravel::Result<DataBreach> {
    let id = client_requests::once(account, input.client_key, "data_breach.record", async || {
        let breach = create!(DataBreach {
            reported_by: account.id,
            ..&input
        })
        .await?;
        Entry::new(account, role, "DATA_BREACH_RECORDED")
            .entity("data_breach", breach.id)
            .record()
            .await?;
        tell_admins_and_head(&Notice {
            kind: "data_breach.reported",
            title: "Có báo cáo lộ dữ liệu".to_owned(),
            body: "Mở ứng dụng để xem và xử lý ngay.".to_owned(),
        })
        .await?;

        Ok(breach.id)
    })
    .await?;

    DataBreach::find_or_fail(id).await
}

pub async fn update(
    account: &Account,
    role: &str,
    mut breach: DataBreach,
    input: BreachProgress,
) -> laravel::Result<DataBreach> {
    let fields = input.changed();
    let tells_somebody = ["attack_reported_at", "authority_notified_at", "patients_notified_at"]
        .iter()
        .any(|field| fields.contains(field));

    db::transaction(async |_| {
        if !input.breach_level.is_missing() {
            update!(breach {
                concluded_by: account.id,
                concluded_at: laravel::now(),
            })
            .await?;
        }
        update!(breach { ..&input }).await?;

        let action = if tells_somebody {
            "BREACH_NOTICE_SENT"
        } else {
            "DATA_BREACH_UPDATED"
        };
        Entry::new(account, role, action)
            .entity("data_breach", breach.id)
            .changed(&fields)
            .record()
            .await
    })
    .await?;

    Ok(breach)
}

async fn tell_admins_and_head(notice: &Notice) -> laravel::Result<()> {
    for admin in permissions::holders(Permission::DataBreachesManage).await? {
        notify::account(admin.id, notice).await?;
    }

    notify::head(notice).await
}

/// Reminds the administrators and the head of every deadline that nobody recorded as met.
pub async fn remind() -> laravel::Result<()> {
    let open = DataBreach::query()
        .filter(
            (DataBreach::is_attack.eq(true) & DataBreach::attack_reported_at.is_null())
                | DataBreach::authority_notified_at.is_null()
                | DataBreach::patients_notified_at.is_null(),
        )
        .filter(DataBreach::patient_reminders_sent.lt(2) | DataBreach::authority_reminders_sent.lt(2))
        .get()
        .await?;

    for mut breach in open {
        let attack = if breach.is_attack && breach.attack_reported_at.is_none() {
            breach.reminders_due(ATTACK_HOURS)
        } else {
            0
        };
        let due = breach.reminders_due(NOTIFY_HOURS);
        let authority = if breach.authority_notified_at.is_none() { due } else { 0 };
        let patients = if breach.patients_notified_at.is_none() { due } else { 0 };

        let late = [
            (
                attack > breach.attack_reminders_sent,
                "báo cơ quan về vụ tấn công (24 giờ)",
            ),
            (
                authority > breach.authority_reminders_sent,
                "báo cơ quan chuyên trách (72 giờ)",
            ),
            (patients > breach.patient_reminders_sent, "báo người bệnh (72 giờ)"),
        ]
        .into_iter()
        .filter_map(|(is_due, what)| is_due.then_some(what))
        .collect::<Vec<_>>();
        if late.is_empty() {
            continue;
        }

        db::transaction(async |_| {
            update!(breach {
                attack_reminders_sent: attack.max(breach.attack_reminders_sent),
                authority_reminders_sent: authority.max(breach.authority_reminders_sent),
                patient_reminders_sent: patients.max(breach.patient_reminders_sent),
            })
            .await?;
            tell_admins_and_head(&Notice {
                kind: "data_breach.deadline",
                title: "Nhắc hạn xử lý lộ dữ liệu".to_owned(),
                body: format!("Chưa ghi nhận: {}.", late.join(", ")),
            })
            .await
        })
        .await?;
    }

    Ok(())
}
