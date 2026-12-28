use laravel::db;
use laravel::model::update;

use crate::models::{Proposal, ProposalStatus};
use crate::services::notify::{self, notice};
use crate::services::{clinic_time, working_days};

/// Reminds the main doctor of proposals that wait too long, and the head too the second time.
pub async fn remind() -> laravel::Result<()> {
    let waiting = Proposal::query()
        .filter(Proposal::status.eq(ProposalStatus::Pending) & Proposal::reminders_sent.lt(2))
        .get()
        .await?;

    for mut proposal in waiting {
        let due = working_days::reminders_due(clinic_time::date_of(proposal.created_at)).await?;
        if due <= proposal.reminders_sent {
            continue;
        }

        db::transaction(async |_| {
            update!(proposal { reminders_sent: due }).await?;
            let news = notice(
                "proposal.waiting",
                "Đề nghị đang chờ",
                "Có đề nghị của KTV chờ trả lời quá hạn. Mở ứng dụng để xử lý.",
            );
            notify::account(proposal.doctor_id, &news).await?;
            if due > 1 {
                notify::head(&news).await?;
            }

            Ok(())
        })
        .await?;
    }

    Ok(())
}
