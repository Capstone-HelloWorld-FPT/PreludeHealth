//! Visits that only have a week, because no shift is confirmed that far ahead.

use laravel::db;
use laravel::model::update;
use laravel::prelude::*;
use laravel::time::civil::Date;

use crate::models::{CallTask, CallTaskKind, Visit, VisitStatus};
use crate::port::shifts::Shifts;
use crate::services::call_tasks::{self, Subject};
use crate::services::clinic_time;
use crate::services::notify::{self, notice};
use crate::services::settings::number_if_set;

pub fn monday_of(day: Date) -> Date {
    day.minus(i64::from(day.weekday().to_monday_zero_offset()).days())
}

/// The reception can now give a time to whoever was planned for this week.
pub async fn shift_confirmed(doctor_id: i64, work_date: Date) -> laravel::Result<()> {
    let visits = Visit::query()
        .filter(Visit::doctor_id.eq(doctor_id) & Visit::status.eq(VisitStatus::Planned))
        .filter(Visit::planned_week.eq(monday_of(work_date)))
        .get()
        .await?;

    for visit in visits {
        call_tasks::add(visit.patient_id, CallTaskKind::BookPlanned, Subject::visit(visit.id)).await?;
    }

    Ok(())
}

/// The week was confirmed before the visit was planned, so [`shift_confirmed`] won't come for it.
pub async fn ask_when_week_has_shift(visit: &Visit) -> laravel::Result<()> {
    let Some(monday) = visit.planned_week else {
        return Ok(());
    };
    let shifts = laravel::resolve::<dyn Shifts>().await?;
    if shifts.has_shift_in_week(visit.doctor_id, monday).await? {
        call_tasks::add(visit.patient_id, CallTaskKind::BookPlanned, Subject::visit(visit.id)).await?;
    }

    Ok(())
}

/// Tells the head and the main doctor about a planned week that comes close without a confirmed shift.
pub async fn alert_missing_shifts() -> laravel::Result<()> {
    let Some(days) = number_if_set("follow_up_plan_alert_days").await? else {
        return Ok(());
    };
    let with_shift = CallTask::query()
        .filter(CallTask::kind.eq(CallTaskKind::BookPlanned) & CallTask::visit_id.is_not_null())
        .select_column(CallTask::visit_id);
    let close = Visit::query()
        .filter(Visit::status.eq(VisitStatus::Planned) & Visit::plan_alerted_at.is_null())
        .filter(Visit::planned_week.le(clinic_time::today().plus(days.days())))
        .filter(Visit::id.is_not_in(with_shift))
        .get()
        .await?;

    for mut visit in close {
        db::transaction(async |_| {
            update!(visit {
                plan_alerted_at: laravel::now(),
            })
            .await?;
            let news = notice(
                "visit.no_shift",
                "Chưa có ca cho tuần tái khám",
                "Sắp tới tuần tái khám dự kiến mà chưa chốt ca. Mở ứng dụng để xem.",
            );
            notify::account(visit.doctor_id, &news).await?;
            notify::head(&news).await
        })
        .await?;
    }

    Ok(())
}
