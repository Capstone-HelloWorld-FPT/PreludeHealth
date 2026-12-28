//! Who an account is to a patient right now, and whether that lets it do something (ADR-05, spec section 2).

use laravel::str::Uuid;

use crate::models::{Account, Patient, Representative};
use crate::port::care::{Care, Relation};
use crate::port::caregivers::{CaregiverGroup, Caregivers};
use crate::port::consents::{Consents, Purpose};
use crate::port::decision_makers::{DecisionMaker, DecisionMakers};
use crate::port::heads::Heads;
use crate::services::audit::Entry;
use crate::services::permissions::{self, Permission, PermissionContext};

/// The relation to the patient. Those who treat also need the permission, and lose access with either one.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Party {
    MainDoctor(Permission),
    CoveringDoctor(Permission),
    DepartmentHead,
    /// Decides when the head would decide about their own patient or record.
    SecondApprover,
    Therapist(Permission),
    CoveringTherapist(Permission),
    /// Staff at the desk: the permission alone opens every patient.
    Reception(Permission),
    /// The patient, looking at their own data.
    Patient,
    /// Whoever decides for the patient: the patient, or their representative when they can't.
    Decider,
    Caregiver(CaregiverGroup),
}

/// What the account acts as in one request.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Actor {
    pub party: Party,
    /// The head this account stands in for.
    pub acting_for: Option<i64>,
    is_representative: bool,
}

impl Actor {
    fn new(party: Party) -> Self {
        Self {
            party,
            acting_for: None,
            is_representative: false,
        }
    }

    /// The name the log keeps.
    pub fn role(&self) -> &'static str {
        match self.party {
            Party::MainDoctor(_) => "main_doctor",
            Party::CoveringDoctor(_) => "covering_doctor",
            Party::DepartmentHead => "department_head",
            Party::SecondApprover => "second_approver",
            Party::Therapist(_) => "therapist",
            Party::CoveringTherapist(_) => "covering_therapist",
            Party::Reception(_) => "receptionist",
            Party::Decider if self.is_representative => "representative",
            Party::Patient | Party::Decider => "patient",
            Party::Caregiver(_) => "caregiver",
        }
    }

    /// Whether this is the patient's side rather than the clinic's.
    pub fn is_patient_side(&self) -> bool {
        matches!(self.party, Party::Patient | Party::Decider | Party::Caregiver(_))
    }

    pub fn entry(&self, account: &Account, action: &str) -> Entry {
        let entry = Entry::new(account, self.role(), action);

        match self.acting_for {
            Some(head) => entry.acting_for(head),
            None => entry,
        }
    }
}

/// The first of `allowed` that the account is to this patient.
pub async fn find(account: &Account, patient: &Patient, allowed: &[Party]) -> laravel::Result<Option<Actor>> {
    // Nobody uses their staff rights on their own record...
    let is_own_record = patient.account_id == Some(account.id);
    let relations = if is_own_record {
        Vec::new()
    } else {
        laravel::resolve::<dyn Care>()
            .await?
            .relations(account.id, patient.id)
            .await?
    };

    for &party in allowed {
        let actor = match party {
            Party::DepartmentHead | Party::SecondApprover | Party::Reception(_) if is_own_record => None,
            Party::MainDoctor(permission)
            | Party::CoveringDoctor(permission)
            | Party::Therapist(permission)
            | Party::CoveringTherapist(permission) => {
                (is_related(&relations, party) && holds(account, permission).await?).then(|| Actor::new(party))
            }
            Party::DepartmentHead => head(account).await?,
            Party::SecondApprover => {
                let second = laravel::resolve::<dyn Heads>().await?.second_approver().await?;
                (second == Some(account.id)).then(|| Actor::new(party))
            }
            Party::Reception(permission) => holds(account, permission).await?.then(|| Actor::new(party)),
            Party::Patient => (is_own_record && uses_app(patient.id).await?).then(|| Actor::new(party)),
            Party::Decider => decider(account, patient).await?,
            Party::Caregiver(group) => laravel::resolve::<dyn Caregivers>()
                .await?
                .may_see(account.id, patient.id, group)
                .await?
                .then(|| Actor::new(party)),
        };
        if actor.is_some() {
            return Ok(actor);
        }
    }

    Ok(None)
}

/// Like [`find`], but refuses and logs the attempt. Call it before opening a transaction.
pub async fn require(
    account: &Account,
    patient: &Patient,
    allowed: &[Party],
    entity: (&str, Uuid),
) -> laravel::Result<Actor> {
    if let Some(actor) = find(account, patient, allowed).await? {
        return Ok(actor);
    }

    denied(account)
        .patient(patient.id)
        .entity(entity.0, entity.1)
        .record()
        .await?;

    Err(laravel::abort(403))
}

/// Whether the account's roles, or the account itself, have the permission everywhere.
pub async fn holds(account: &Account, permission: Permission) -> laravel::Result<bool> {
    permissions::check(account, permission, &PermissionContext::global()).await
}

/// For lists that aren't about one patient.
pub async fn require_permission(account: &Account, permission: Permission) -> laravel::Result<()> {
    if holds(account, permission).await? {
        return Ok(());
    }

    denied(account).record().await?;

    Err(laravel::abort(403))
}

/// An attempt nobody let through. The role is unknown: the account had none that counts here.
pub fn denied(account: &Account) -> Entry {
    Entry::new(account, "none", "ACCESS_DENIED").denied()
}

/// The head or their delegate, whoever the patient is.
pub async fn head(account: &Account) -> laravel::Result<Option<Actor>> {
    let head = laravel::resolve::<dyn Heads>().await?.current().await?;

    Ok(head.filter(|head| head.account_id == account.id).map(|head| Actor {
        acting_for: head.acting_for_id,
        ..Actor::new(Party::DepartmentHead)
    }))
}

/// Whether the patient agreed to use the application. Without that they are phoned instead.
pub async fn uses_app(patient_id: Uuid) -> laravel::Result<bool> {
    laravel::resolve::<dyn Consents>()
        .await?
        .allows(patient_id, Purpose::AppAccount)
        .await
}

/// The account of whoever decides for the patient, if they have one.
pub async fn decider_account(patient: &Patient) -> laravel::Result<Option<(i64, bool)>> {
    let decision_maker = laravel::resolve::<dyn DecisionMakers>()
        .await?
        .for_patient(patient.id)
        .await?;

    Ok(match decision_maker {
        DecisionMaker::Patient => patient.account_id.map(|id| (id, false)),
        DecisionMaker::Representative(id) => Representative::find(id)
            .await?
            .filter(|it| it.ended_at.is_none())
            .and_then(|it| it.account_id)
            .map(|id| (id, true)),
        DecisionMaker::TemporarySigner | DecisionMaker::DepartmentHead => None,
    })
}

async fn decider(account: &Account, patient: &Patient) -> laravel::Result<Option<Actor>> {
    let Some((account_id, is_representative)) = decider_account(patient).await? else {
        return Ok(None);
    };
    if account_id != account.id || !uses_app(patient.id).await? {
        return Ok(None);
    }

    Ok(Some(Actor {
        is_representative,
        ..Actor::new(Party::Decider)
    }))
}

fn is_related(relations: &[Relation], party: Party) -> bool {
    relations.iter().any(|relation| {
        matches!(
            (relation, party),
            (Relation::MainDoctor, Party::MainDoctor(_))
                | (Relation::CoveringDoctor, Party::CoveringDoctor(_))
                | (Relation::Therapist, Party::Therapist(_))
                | (Relation::CoveringTherapist, Party::CoveringTherapist(_))
        )
    })
}
