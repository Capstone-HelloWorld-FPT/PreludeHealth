//! The numbers and choices the clinic decides, from section 7.1 of the SRS. Each change adds a version.

use std::collections::BTreeMap;

use async_trait::async_trait;
use laravel::container::singleton;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::ClinicSetting;
use crate::port::settings::{Choices, Settings, TherapistAssigner};
use crate::services::refusal::Refusal;

/// Far above any sensible number, and low enough that adding it to a date never overflows.
const MAX_COUNT: i64 = 10_000;

/// A mistake in the code that asks, not something the clinic can fix.
#[derive(Debug, thiserror::Error)]
#[error("`{0}` isn't one of the clinic's numbers")]
pub struct UnknownNumber(String);

/// Who may change a setting.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Owner {
    DepartmentHead,
    Admin,
}

/// What applies while nobody has saved the setting.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Effect {
    /// Nothing, and there is nothing to suggest.
    MustSet,
    /// Nothing either, but the form is filled in for the owner to check and save.
    Suggested,
    /// The preset. Never used for a clinical number.
    Default,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(untagged)]
pub enum Preset {
    Number(i64),
    Switch(bool),
    Word(&'static str),
}

#[derive(Clone, Copy, Debug)]
enum Kind {
    Number { min: i64, max: i64, step: i64 },
    Switch,
    OneOf(&'static [&'static str]),
}

#[derive(Clone, Copy, Debug)]
pub struct Definition {
    pub key: &'static str,
    pub label: &'static str,
    pub owner: Owner,
    pub effect: Effect,
    pub preset: Option<Preset>,
    kind: Kind,
}

const fn must_set(key: &'static str, label: &'static str) -> Definition {
    Definition {
        key,
        label,
        owner: Owner::DepartmentHead,
        effect: Effect::MustSet,
        preset: None,
        kind: Kind::Number {
            min: 1,
            max: MAX_COUNT,
            step: 1,
        },
    }
}

const fn suggested(key: &'static str, label: &'static str, number: i64) -> Definition {
    Definition {
        effect: Effect::Suggested,
        preset: Some(Preset::Number(number)),
        ..must_set(key, label)
    }
}

const fn technical(key: &'static str, label: &'static str, number: i64) -> Definition {
    Definition {
        owner: Owner::Admin,
        effect: Effect::Default,
        ..suggested(key, label, number)
    }
}

const fn choice(key: &'static str, label: &'static str, preset: Preset, kind: Kind) -> Definition {
    Definition {
        effect: Effect::Default,
        preset: Some(preset),
        kind,
        ..must_set(key, label)
    }
}

/// Every setting there is, in the order the settings screen shows them.
pub const ALL: &[Definition] = &[
    suggested("missed_sessions_limit", "Số buổi vắng liên tiếp thì báo", 3),
    suggested("reassess_after_absent_days", "Số ngày vắng thì phải lượng giá lại", 14),
    Definition {
        kind: Kind::Number {
            min: 5,
            max: 100,
            step: 5,
        },
        ..suggested(
            "barthel_worsening_points",
            "Barthel giảm từ bao nhiêu điểm là xấu đi",
            10,
        )
    },
    must_set("caregiver_link_pending_days", "Số ngày chờ duyệt liên kết người nhà"),
    must_set("waitlist_days", "Hạn danh sách chờ bác sĩ và KTV (ngày)"),
    must_set("hours_change_report_days", "Hạn báo Sở Y tế khi chỉ đổi giờ làm (ngày)"),
    suggested("contact_attempts_min", "Số lần gọi người vắng, ít nhất", 3),
    suggested("contact_attempts_window_days", "Gọi người vắng trong bao nhiêu ngày", 7),
    suggested(
        "absence_review_working_days",
        "Hạn bác sĩ xem xét người vắng (ngày làm việc)",
        2,
    ),
    suggested(
        "closure_approval_working_days",
        "Hạn Trưởng khoa duyệt đóng đợt (ngày làm việc)",
        2,
    ),
    suggested("close_notice_days", "Báo trước khi đóng vì mất liên lạc (ngày)", 21),
    suggested(
        "close_notice_unread_days",
        "Tin chưa xem bao nhiêu ngày thì gửi thư hoặc gọi",
        10,
    ),
    suggested("stop_commitment_days", "Hạn ký cam kết xin dừng (ngày)", 14),
    suggested(
        "discontinuation_notice_days",
        "Báo trước khi bác sĩ ngừng điều trị (ngày)",
        14,
    ),
    suggested("continuation_days", "Khoảng mở đợt tiếp nối (ngày)", 90),
    suggested("home_follow_months_max", "Theo dõi tại nhà sau khi đóng đợt (tháng)", 6),
    suggested("follow_up_tolerance_days", "Khoảng tái khám cho phép (± ngày)", 3),
    suggested(
        "follow_up_plan_alert_days",
        "Nhắc trước khi tuần tái khám chưa có ca (ngày)",
        14,
    ),
    suggested(
        "emergency_identity_months",
        "Hạn chờ danh tính của hồ sơ cấp cứu (tháng)",
        1,
    ),
    suggested("skipped_days_limit", "Số ngày bỏ tập liên tiếp thì báo", 3),
    Definition {
        kind: Kind::Number {
            min: 1,
            max: 100,
            step: 1,
        },
        ..suggested("adherence_percent_min", "Tỉ lệ ngày tập tối thiểu trong 7 ngày (%)", 50)
    },
    suggested("alert_urgent_accept_minutes", "Cảnh báo Khẩn cấp: hạn nhận (phút)", 5),
    suggested(
        "alert_urgent_result_minutes",
        "Cảnh báo Khẩn cấp: hạn ghi kết quả (phút)",
        30,
    ),
    suggested("alert_caution_accept_minutes", "Cảnh báo Chú ý: hạn nhận (phút)", 60),
    suggested(
        "alert_caution_call_attempts",
        "Cảnh báo Chú ý: số lần gọi lại, ít nhất",
        3,
    ),
    suggested("hospital_label_days", "Nằm viện bao lâu thì phải quyết định (ngày)", 30),
    suggested("video_max_seconds", "Video bài tập dài tối đa (giây)", 120),
    suggested("video_max_megabytes", "Video bài tập nặng tối đa (MB)", 100),
    suggested(
        "evidence_max_days",
        "Tuổi tối đa của bằng chứng khi đổi giai đoạn (ngày)",
        14,
    ),
    suggested(
        "pending_reminder_working_days",
        "Nhắc bác sĩ khi việc còn chờ (ngày làm việc)",
        2,
    ),
    suggested("late_change_hours", "Đổi lịch sát giờ thì lễ tân gọi (giờ)", 24),
    suggested("slot_minutes", "Độ dài khung giờ (phút)", 30),
    suggested("slot_capacity", "Số người tối đa mỗi khung", 1),
    suggested(
        "paper_mode_after_minutes",
        "Mất kết nối bao lâu thì chuyển sang giấy (phút)",
        10,
    ),
    suggested("backfill_urgent_hours", "Hạn nhập bù việc an toàn sau sự cố (giờ)", 1),
    suggested("offline_exercise_hours", "Bài tập tải sẵn dùng được bao lâu (giờ)", 24),
    choice(
        "therapist_assigned_by",
        "Ai xếp KTV",
        Preset::Word("receptionist"),
        Kind::OneOf(&["receptionist", "main_doctor"]),
    ),
    choice(
        "caution_exercises_at_home",
        "Cho tập bài Thận trọng ở nhà",
        Preset::Switch(false),
        Kind::Switch,
    ),
    choice(
        "discharge_paper_required",
        "Bắt buộc có giấy ra viện",
        Preset::Switch(false),
        Kind::Switch,
    ),
    technical("login_failures_max", "Sai mật khẩu bao nhiêu lần thì tạm khóa", 5),
    technical("login_lock_minutes", "Tạm khóa đăng nhập bao lâu (phút)", 15),
    technical("staff_session_hours", "Phiên của nhân viên (giờ)", 12),
    technical("client_session_days", "Phiên của người bệnh, người nhà (ngày)", 30),
    technical("staff_idle_minutes", "Không thao tác thì khóa màn hình (phút)", 15),
    Definition {
        effect: Effect::Suggested,
        ..technical(
            "closure_calendar_reminder_days",
            "Nhắc nhập lịch nghỉ năm sau trước (ngày)",
            30,
        )
    },
    Definition {
        effect: Effect::Suggested,
        ..technical("terms_notice_days", "Báo trước khi đổi điều khoản (ngày)", 15)
    },
    technical(
        "complaint_answer_working_days",
        "Hạn trả lời khiếu nại (ngày làm việc)",
        7,
    ),
    technical("file_link_minutes", "Hạn của đường dẫn mở file (phút)", 5),
];

impl Definition {
    pub fn find(key: &str) -> Option<&'static Self> {
        ALL.iter().find(|setting| setting.key == key)
    }

    /// What the value must be, when it isn't that.
    pub fn problem(&self, value: &Value) -> Option<String> {
        match self.kind {
            Kind::Number { min, max, step } => {
                let fits = value
                    .as_i64()
                    .is_some_and(|number| (min..=max).contains(&number) && number % step == 0);
                let multiple = if step > 1 {
                    format!(" and a multiple of {step}")
                } else {
                    String::new()
                };

                (!fits).then(|| format!("The value must be a whole number from {min} to {max}{multiple}."))
            }
            Kind::Switch => (!value.is_boolean()).then(|| "The value must be true or false.".to_owned()),
            Kind::OneOf(words) => {
                let fits = value.as_str().is_some_and(|word| words.contains(&word));

                (!fits).then(|| format!("The value must be one of: {}.", words.join(", ")))
            }
        }
    }

    /// What applies while nobody has saved the setting.
    pub fn default(&self) -> Option<Value> {
        self.preset
            .filter(|_| self.effect == Effect::Default)
            .map(|preset| json!(preset))
    }
}

/// The version of the setting in force, if anybody has saved one.
pub async fn latest(key: &str) -> laravel::Result<Option<ClinicSetting>> {
    ClinicSetting::query()
        .filter(ClinicSetting::setting_key.eq(key))
        .order_by(ClinicSetting::version_no.desc())
        .first()
        .await
}

/// The version in force of every setting somebody has saved.
pub async fn all_latest() -> laravel::Result<BTreeMap<String, ClinicSetting>> {
    let versions = ClinicSetting::query()
        .order_by(ClinicSetting::version_no.asc())
        .get()
        .await?;

    Ok(versions
        .into_iter()
        .map(|version| (version.setting_key.clone(), version))
        .collect())
}

/// Asks the database every time, so a change applies from the moment it is saved.
pub struct ClinicSettings;

#[singleton(as = dyn Settings)]
async fn settings() -> laravel::Result<ClinicSettings> {
    Ok(ClinicSettings)
}

#[async_trait]
impl Settings for ClinicSettings {
    async fn number(&self, key: &str) -> laravel::Result<i64> {
        let value = in_force(key).await?;

        value.as_i64().ok_or_else(|| UnknownNumber(key.to_owned()).into())
    }

    async fn choices(&self) -> laravel::Result<Choices> {
        Ok(Choices {
            therapist_assigned_by: if in_force("therapist_assigned_by").await? == "main_doctor" {
                TherapistAssigner::MainDoctor
            } else {
                TherapistAssigner::Receptionist
            },
            caution_exercises_at_home: in_force("caution_exercises_at_home").await? == true,
            discharge_paper_required: in_force("discharge_paper_required").await? == true,
        })
    }
}

async fn in_force(key: &str) -> laravel::Result<Value> {
    let Some(definition) = Definition::find(key) else {
        return Err(UnknownNumber(key.to_owned()).into());
    };
    if let Some(saved) = latest(key).await? {
        return Ok(saved.value);
    }

    definition.default().ok_or_else(|| Refusal::setting_missing(key).into())
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeSet;

    use super::*;

    #[test]
    fn every_preset_is_a_value_the_setting_accepts() {
        for setting in ALL {
            assert_eq!(
                setting.preset.is_none(),
                setting.effect == Effect::MustSet,
                "{}",
                setting.key
            );
            if let Some(preset) = setting.preset {
                assert_eq!(setting.problem(&json!(preset)), None, "{}", setting.key);
            }
        }
        let keys: BTreeSet<_> = ALL.iter().map(|setting| setting.key).collect();
        assert_eq!(keys.len(), ALL.len());
    }

    #[test]
    fn the_department_heads_numbers_never_apply_by_themselves() {
        for setting in ALL {
            if setting.owner == Owner::DepartmentHead && matches!(setting.preset, Some(Preset::Number(_))) {
                assert_eq!(setting.effect, Effect::Suggested, "{}", setting.key);
            }
        }
    }
}
