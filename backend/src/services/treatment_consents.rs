//! What the patient, or whoever decides for them, said about a roadmap.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::model::create;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use crate::models::{
    Account, DeciderKind, Representative, RoadmapVersion, RoadmapVersionStatus, SigningMethod, TreatmentConsent,
    TreatmentDecision,
};
use crate::port::consents::Consents;
use crate::port::decision_makers::{DecisionMaker, DecisionMakers};
use crate::port::files::Files;
use crate::port::heads::Heads;
use crate::port::treatment_consents::TreatmentConsents;
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::client_requests;
use crate::services::notify::{self, notice};
use crate::services::people::{AccountRef, People};
use crate::services::refusal::Refusal;

#[laravel::input]
#[validate(authenticated)]
pub struct NewTreatmentConsent {
    pub client_key: Uuid,
    pub explained_by_id: i64,
    pub decision: TreatmentDecision,
    pub method: SigningMethod,
    pub otp: Option<String>,
    pub evidence_file_id: Option<Uuid>,
    pub reason: Option<String>,
}

#[derive(Serialize)]
pub struct ConsentView {
    id: Uuid,
    roadmap_version_id: Option<Uuid>,
    explained_by: AccountRef,
    decided_by_kind: DeciderKind,
    decided_by_name: String,
    decision: TreatmentDecision,
    method: SigningMethod,
    reason: Option<String>,
    decided_at: Timestamp,
}

impl ConsentView {
    pub async fn new(consent: TreatmentConsent) -> laravel::Result<Self> {
        let people = People::load([consent.explained_by], []).await?;

        Ok(Self {
            explained_by: people.account(consent.explained_by)?,
            id: consent.id,
            roadmap_version_id: consent.roadmap_version_id,
            decided_by_kind: consent.decider_type,
            decided_by_name: consent.decider_name,
            decision: consent.decision,
            method: consent.method,
            reason: consent.reason,
            decided_at: consent.decided_at,
        })
    }
}

struct Decider {
    kind: DeciderKind,
    name: String,
    representative_id: Option<Uuid>,
    doctor_id: Option<i64>,
}

pub async fn record(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    version_id: Uuid,
    input: NewTreatmentConsent,
) -> laravel::Result<TreatmentConsent> {
    let id = client_requests::once(account, input.client_key, "treatment_consent.record", async || {
        case.lock().await?;
        let version = RoadmapVersion::find_or_fail(version_id).await?;
        if version.status != RoadmapVersionStatus::Approved {
            return Err(Refusal::new("roadmap_not_approved", "Only an approved roadmap can be agreed to.").into());
        }
        if case.main_doctor_id().await? != Some(input.explained_by_id) {
            invalid!(explained_by_id => "The main doctor explains the treatment.");
        }
        check_signature(account, case, &input).await?;

        let decider = decider(case).await?;
        let consent = create!(TreatmentConsent {
            episode_id: case.episode.id,
            roadmap_version_id: version.id,
            explained_by: input.explained_by_id,
            decider_type: decider.kind,
            decider_name: decider.name,
            representative_id: decider.representative_id,
            decider_doctor_id: decider.doctor_id,
            decision: input.decision,
            method: input.method,
            evidence_file_id: input.evidence_file_id,
            reason: input.reason.clone(),
            decided_at: laravel::now(),
        })
        .await?;
        actor
            .entry(account, "TREATMENT_CONSENT_RECORDED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("treatment_consent", consent.id)
            .record()
            .await?;
        tell_staff(case, input.decision).await?;

        Ok(consent.id)
    })
    .await?;

    TreatmentConsent::find_or_fail(id).await
}

/// The latest decision about this version or an earlier one it adds nothing to.
pub async fn latest(version: &RoadmapVersion) -> laravel::Result<Option<TreatmentConsent>> {
    let root = version.consent_root_id.unwrap_or(version.id);
    let versions = RoadmapVersion::query()
        .filter(RoadmapVersion::consent_root_id.eq(root) | RoadmapVersion::id.eq(root))
        .pluck(RoadmapVersion::id)
        .await?;

    TreatmentConsent::query()
        .filter(TreatmentConsent::roadmap_version_id.is_in(versions))
        .order_by(TreatmentConsent::decided_at.desc())
        .order_by(TreatmentConsent::id.desc())
        .first()
        .await
}

pub async fn is_agreed(version: &RoadmapVersion) -> laravel::Result<bool> {
    Ok(latest(version)
        .await?
        .is_some_and(|it| it.decision == TreatmentDecision::Agreed))
}

/// Somebody present signs on paper or a tablet, which leaves a file; somebody away sends back a code.
async fn check_signature(account: &Account, case: &Case, input: &NewTreatmentConsent) -> laravel::Result<()> {
    if input.method == SigningMethod::Otp {
        let code = input.otp.as_deref().unwrap_or_default();
        let is_right = laravel::resolve::<dyn Consents>()
            .await?
            .use_signing_code(case.patient.id, code)
            .await?;
        if !is_right {
            invalid!(otp => "This code is wrong or has expired.");
        }

        return Ok(());
    }

    let is_signed = match input.evidence_file_id {
        Some(file) => {
            laravel::resolve::<dyn Files>()
                .await?
                .is_usable(file, "treatment_consent", account.id)
                .await?
        }
        None => false,
    };
    if !is_signed {
        invalid!(evidence_file_id => "Attach the signed paper or the signature.");
    }

    Ok(())
}

async fn decider(case: &Case) -> laravel::Result<Decider> {
    let decision_maker = laravel::resolve::<dyn DecisionMakers>()
        .await?
        .for_patient(case.patient.id)
        .await?;
    let by = |kind, name| Decider {
        kind,
        name,
        representative_id: None,
        doctor_id: None,
    };

    Ok(match decision_maker {
        DecisionMaker::Patient => by(DeciderKind::Patient, case.patient.full_name()),
        DecisionMaker::Representative(id) => Decider {
            representative_id: Some(id),
            ..by(
                DeciderKind::Representative,
                Representative::find_or_fail(id).await?.full_name,
            )
        },
        DecisionMaker::TemporarySigner => by(
            DeciderKind::TemporarySigner,
            case.patient.contact_name.clone().unwrap_or_default(),
        ),
        DecisionMaker::DepartmentHead => {
            let head = laravel::resolve::<dyn Heads>()
                .await?
                .current()
                .await?
                .ok_or_else(|| Refusal::new("head_unavailable", "Nobody acts as the head now."))?;
            Decider {
                doctor_id: Some(head.account_id),
                ..by(
                    DeciderKind::DepartmentHead,
                    Account::find_or_fail(head.account_id).await?.full_name(),
                )
            }
        }
    })
}

async fn tell_staff(case: &Case, decision: TreatmentDecision) -> laravel::Result<()> {
    let text = match decision {
        TreatmentDecision::Agreed => "Đã ghi đồng ý điều trị. Mở ứng dụng để xem.",
        TreatmentDecision::Refused | TreatmentDecision::Withdrawn => {
            "Người bệnh chưa đồng ý điều trị, không bắt đầu buổi tập. Mở ứng dụng để xem."
        }
    };
    let news = notice("treatment_consent.recorded", "Đồng ý điều trị", text);
    let mut staff = case.therapist_ids().await?;
    staff.extend(case.main_doctor_id().await?);

    notify::accounts(staff, &news).await
}

pub struct StoredTreatmentConsents;

#[async_trait]
impl TreatmentConsents for StoredTreatmentConsents {
    async fn is_agreed(&self, roadmap_version_id: Uuid) -> laravel::Result<bool> {
        match RoadmapVersion::find(roadmap_version_id).await? {
            Some(version) => is_agreed(&version).await,
            None => Ok(false),
        }
    }
}

#[singleton(as = dyn TreatmentConsents)]
async fn treatment_consents() -> laravel::Result<StoredTreatmentConsents> {
    Ok(StoredTreatmentConsents)
}
