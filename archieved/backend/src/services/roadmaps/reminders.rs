use laravel::db;
use laravel::model::update;

use crate::models::{RoadmapVersion, RoadmapVersionStatus};
use crate::services::notify::{self, notice};
use crate::services::{cases, clinic_time, working_days};

/// Reminds the main doctor of drafts that wait too long, and the head after the second reminder.
pub async fn remind() -> laravel::Result<()> {
    let waiting = RoadmapVersion::query()
        .filter(RoadmapVersion::status.eq(RoadmapVersionStatus::Draft) & RoadmapVersion::reminders_sent.lt(2))
        .get()
        .await?;

    for mut draft in waiting {
        let due = working_days::reminders_due(clinic_time::date_of(draft.created_at)).await?;
        if due <= draft.reminders_sent {
            continue;
        }

        db::transaction(async |_| {
            update!(draft { reminders_sent: due }).await?;
            let news = notice(
                "roadmap.draft_waiting",
                "Bản nháp lộ trình đang chờ",
                "Có bản nháp lộ trình chờ duyệt quá hạn. Mở ứng dụng để xử lý.",
            );
            if let Some(doctor) = cases::main_doctor_id(draft.episode_id).await? {
                notify::account(doctor, &news).await?;
            }
            if due > 1 {
                notify::head(&news).await?;
            }

            Ok(())
        })
        .await?;
    }

    Ok(())
}
