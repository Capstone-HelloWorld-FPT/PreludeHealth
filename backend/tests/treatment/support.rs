//! A clinic with one patient in treatment, where every answer of the API is also compared with `port/contract/`.

use std::sync::Arc;

use app::models::{
    AccessLog, Account, AssignRole, Assignment, ClinicalRecord, ClinicalStage, ClinicalStageStatus, Condition, Doctor,
    Document, DocumentSection, DocumentStatus, EpisodeStatus, ItemGroup, ItemOrigin, Patient, PermissionNode,
    ProfileStatus, RoadmapItem, RoadmapItemLabel, RoadmapVersion, RoadmapVersionStatus, SessionStatus, SubjectType,
    Technique, Therapist, TherapistSkill, TherapySession, TherapyType, TreatmentEpisode, Visit, VisitStatus, WorkShift,
};
use app::port::care::{Care, OpenEpisode, Relation};
use app::port::caregivers::{Caregivers, FakeCaregivers};
use app::port::consents::{Consents, FakeConsents, Purpose};
use app::port::decision_makers::{DecisionMakers, FakeDecisionMakers};
use app::port::examinations::{Examinations, LatestExamination};
use app::port::exercise_fit::{ExerciseFit, ExerciseFits, FakeExerciseFits, FitGroup};
use app::port::files::{FakeFiles, Files};
use app::port::heads::{FakeHeads, Head, Heads};
use app::port::notices::{FakeNotices, Notices};
use app::port::settings::{FakeSettings, Settings};
use app::port::shifts::{FakeShifts, HeldSlot, Shifts};
use app::services::jwt;
use app::services::permissions::{NodePattern, Permission};
use async_trait::async_trait;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::testing::prelude::*;
use laravel::time::Timestamp;
use laravel::time::civil::{Date, Time};
use serde_json::{Value, json};

use contract::{Contract, follow, mismatch};

#[path = "../support/contract.rs"]
mod contract;

/// Reads the relations from the tables this work writes, so ending an assignment ends the access.
struct CareFromTables;

#[async_trait]
impl Care for CareFromTables {
    async fn relations(&self, account_id: i64, patient_id: Uuid) -> laravel::Result<Vec<Relation>> {
        let episodes = TreatmentEpisode::query()
            .filter(TreatmentEpisode::patient_id.eq(patient_id))
            .pluck(TreatmentEpisode::id)
            .await?;
        let mut relations = Vec::new();

        for assignment in Assignment::query()
            .filter(Assignment::episode_id.is_in(&episodes) & Assignment::ended_at.is_null())
            .get()
            .await?
        {
            if assignment.doctor_id == Some(account_id) {
                relations.push(Relation::MainDoctor);
            }
            if assignment.therapist_id == Some(account_id) {
                relations.push(Relation::Therapist);
            }
        }
        if Visit::query()
            .filter(Visit::episode_id.is_in(&episodes) & Visit::covering_doctor_id.eq(account_id))
            .filter(Visit::status.eq(VisitStatus::CheckedIn))
            .exists()
            .await?
        {
            relations.push(Relation::CoveringDoctor);
        }
        if TherapySession::query()
            .filter(TherapySession::episode_id.is_in(&episodes) & TherapySession::covering_therapist_id.eq(account_id))
            .filter(TherapySession::status.eq(SessionStatus::CheckedIn))
            .exists()
            .await?
        {
            relations.push(Relation::CoveringTherapist);
        }

        Ok(relations)
    }

    async fn open_episode(&self, patient_id: Uuid) -> laravel::Result<Option<OpenEpisode>> {
        let episode = TreatmentEpisode::query()
            .filter(TreatmentEpisode::patient_id.eq(patient_id) & TreatmentEpisode::status.eq(EpisodeStatus::Admitted))
            .first()
            .await?;
        let Some(episode) = episode else { return Ok(None) };
        let doctor = Assignment::query()
            .filter(Assignment::episode_id.eq(episode.id) & Assignment::ended_at.is_null())
            .filter(Assignment::doctor_id.is_not_null())
            .first()
            .await?;

        Ok(doctor.and_then(|it| it.doctor_id).map(|main_doctor_id| OpenEpisode {
            id: episode.id,
            patient_id,
            main_doctor_id,
        }))
    }
}

/// Reads the examinations from the tables, so a new version made by a test or by the API counts at once.
struct ExaminationsFromTables;

#[async_trait]
impl Examinations for ExaminationsFromTables {
    async fn latest(&self, episode_id: Uuid) -> laravel::Result<Option<LatestExamination>> {
        let record = ClinicalRecord::query()
            .filter(ClinicalRecord::episode_id.eq(episode_id))
            .order_by(ClinicalRecord::version_no.desc())
            .first()
            .await?;
        let Some(record) = record else { return Ok(None) };
        let is_stage_confirmed = Condition::query()
            .filter(Condition::episode_id.eq(episode_id))
            .filter(Condition::clinical_stage_status.eq(ClinicalStageStatus::Confirmed))
            .exists()
            .await?;

        Ok(Some(LatestExamination {
            id: record.id,
            episode_id,
            is_stroke: record.is_stroke,
            is_new_stroke_suspected: record.is_new_stroke_suspected,
            is_stage_confirmed,
            is_outpatient_fit: record.is_outpatient_fit == Some(true),
        }))
    }
}

pub struct Answer {
    pub status: u16,
    pub body: Value,
}

impl Answer {
    #[track_caller]
    pub fn ok(self) -> Value {
        assert!(self.status < 300, "{}: {}", self.status, self.body);
        self.body
    }

    #[track_caller]
    pub fn refused(self, status: u16) -> Value {
        assert_eq!(self.status, status, "{}", self.body);
        self.body
    }

    /// A `409` with this code.
    #[track_caller]
    pub fn conflict(self, code: &str) {
        assert_eq!(
            (self.status, self.body["code"].as_str()),
            (409, Some(code)),
            "{}",
            self.body
        );
    }
}

pub struct Clinic {
    app: Application,
    contract: Contract,
    pub caregivers: Arc<FakeCaregivers>,
    pub consents: Arc<FakeConsents>,
    pub decision_makers: Arc<FakeDecisionMakers>,
    pub files: Arc<FakeFiles>,
    pub fits: Arc<FakeExerciseFits>,
    pub settings: Arc<FakeSettings>,
    pub heads: Arc<FakeHeads>,
    pub notices: Arc<FakeNotices>,
    pub shifts: Arc<FakeShifts>,
}

impl Clinic {
    pub fn open(app: &Application) -> Self {
        let clinic = Self {
            app: app.clone(),
            contract: contract::contract(),
            caregivers: Arc::default(),
            consents: Arc::default(),
            decision_makers: Arc::default(),
            files: Arc::default(),
            fits: Arc::default(),
            settings: Arc::default(),
            heads: Arc::default(),
            notices: Arc::default(),
            shifts: Arc::default(),
        };
        app.swap_as(Arc::new(CareFromTables) as Arc<dyn Care>);
        app.swap_as(Arc::new(ExaminationsFromTables) as Arc<dyn Examinations>);
        app.swap_as(Arc::clone(&clinic.caregivers) as Arc<dyn Caregivers>);
        app.swap_as(Arc::clone(&clinic.consents) as Arc<dyn Consents>);
        app.swap_as(Arc::clone(&clinic.decision_makers) as Arc<dyn DecisionMakers>);
        app.swap_as(Arc::clone(&clinic.files) as Arc<dyn Files>);
        app.swap_as(Arc::clone(&clinic.fits) as Arc<dyn ExerciseFits>);
        app.swap_as(Arc::clone(&clinic.settings) as Arc<dyn Settings>);
        app.swap_as(Arc::clone(&clinic.heads) as Arc<dyn Heads>);
        app.swap_as(Arc::clone(&clinic.notices) as Arc<dyn Notices>);
        app.swap_as(Arc::clone(&clinic.shifts) as Arc<dyn Shifts>);

        clinic
    }

    pub async fn get(&self, who: &Account, url: &str) -> laravel::Result<Answer> {
        self.call(who, "GET", url, Value::Null).await
    }

    pub async fn post(&self, who: &Account, url: &str, body: Value) -> laravel::Result<Answer> {
        self.call(who, "POST", url, body).await
    }

    /// Sends it twice when it succeeds: the second time must answer the same and leave no new log or notice (ADR-15).
    pub async fn put(&self, who: &Account, url: &str, body: Value) -> laravel::Result<Answer> {
        let first = self.call(who, "PUT", url, body.clone()).await?;
        if first.status < 300 {
            let logs = AccessLog::query().count().await?;
            let notices = self.notices.notified.get().len();
            let again = self.call(who, "PUT", url, body).await?;
            assert_eq!(
                (again.status, &again.body),
                (first.status, &first.body),
                "PUT {url} twice"
            );
            assert_eq!(AccessLog::query().count().await?, logs, "PUT {url} twice logs twice");
            assert_eq!(
                self.notices.notified.get().len(),
                notices,
                "PUT {url} twice tells twice"
            );
        }

        Ok(first)
    }

    /// Sends a PUT that must end in a `500`, which the contract doesn't list.
    pub async fn fail(&self, who: &Account, url: &str, body: Value) -> laravel::Result<()> {
        let token = jwt::issue_tokens(who, None).await?.access_token;
        self.app.put(url).token(&token).json(&body).await.assert_status(500);

        Ok(())
    }

    pub async fn patch(&self, who: &Account, url: &str, body: Value) -> laravel::Result<Answer> {
        self.call(who, "PATCH", url, body).await
    }

    pub async fn delete(&self, who: &Account, url: &str) -> laravel::Result<Answer> {
        self.call(who, "DELETE", url, Value::Null).await
    }

    pub async fn call(&self, who: &Account, method: &str, url: &str, body: Value) -> laravel::Result<Answer> {
        let token = jwt::issue_tokens(who, None).await?.access_token;
        let request = match method {
            "GET" => self.app.get(url),
            "POST" => self.app.post(url),
            "PUT" => self.app.put(url),
            "PATCH" => self.app.patch(url),
            _ => self.app.delete(url),
        }
        .token(&token);
        let response = if body.is_null() {
            request.await
        } else {
            request.json(&body).await
        };

        let status = response.status().as_u16();
        let body = if status == 204 { Value::Null } else { response.json() };
        self.compare_with_contract(method, url, status, &body);

        Ok(Answer { status, body })
    }

    fn compare_with_contract(&self, method: &str, url: &str, status: u16, body: &Value) {
        let path = url.split('?').next().unwrap_or(url);
        let fits = |template: &str| {
            let (given, wanted) = (path.split('/'), template.split('/'));
            given.clone().count() == wanted.clone().count()
                && given
                    .zip(wanted)
                    .all(|(given, wanted)| wanted.starts_with('{') || given == wanted)
        };
        let found = self
            .contract
            .iter()
            .flat_map(|(file, document)| {
                document["paths"]
                    .as_object()
                    .into_iter()
                    .flatten()
                    .map(move |it| (file, it))
            })
            // A fixed segment wins over a parameter, as in the router...
            .filter(|(_, (template, _))| fits(template))
            .min_by_key(|(_, (template, _))| template.matches('{').count());
        let Some((file, (_, methods))) = found else {
            panic!("{method} {path} isn't in the contract");
        };
        let spec = &methods[method.to_lowercase()];

        let answer = &spec["responses"][status.to_string()];
        let (file, answer) = match answer["$ref"].as_str() {
            Some(reference) => follow(&self.contract, file, reference).unwrap(),
            None => (file.as_str(), answer),
        };
        assert!(
            answer.is_object(),
            "{method} {path} answered {status}, which the contract doesn't list: {body}"
        );
        if let Some(media) = answer["content"].get("application/json") {
            let problem = mismatch(&self.contract, file, &media["schema"], body);
            assert_eq!(problem, None, "{method} {path} {status}: {body}");
        }
    }

    /// Puts this account at the head of the department.
    pub fn appoint_head(&self, account: &Account) {
        self.heads.current.set(Some(Head {
            account_id: account.id,
            acting_for_id: None,
        }));
    }

    pub fn set_number(&self, key: &str, value: i64) {
        let mut numbers = self.settings.numbers.get();
        numbers.insert(key.to_owned(), value);
        self.settings.numbers.set(numbers);
    }

    /// Confirms a shift of this person that starts in `hours` hours and has one free slot of half an hour.
    pub async fn open_slot(&self, who: &Account, hours: i64) -> laravel::Result<HeldSlot> {
        // Slots start on a whole second, so what the database keeps equals what was sent...
        let starts_at = Timestamp::from_second(laravel::now().timestamp().as_second())?.plus(hours.hours());
        let shift = create!(WorkShift {
            account_id: who.id,
            work_date: starts_at.to_string()[..10].parse::<Date>()?,
            period: "morning",
            starts_at: "08:00:00".parse::<Time>()?,
            ends_at: "11:00:00".parse::<Time>()?,
            slot_minutes: 30_i16,
            slot_capacity: 1_i16,
            status: "confirmed",
        })
        .await?;
        let slot = HeldSlot {
            shift_id: shift.id,
            account_id: who.id,
            starts_at,
            ends_at: starts_at.plus(30.minutes()),
        };
        let mut slots = self.shifts.free_slots.get();
        slots.push(slot.clone());
        self.shifts.free_slots.set(slots);

        Ok(slot)
    }

    /// Says how the fixed rules group each exercise from now on.
    pub fn group(&self, fits: &[(Uuid, FitGroup)]) {
        let fits = fits.iter().map(|&(technique_id, group)| ExerciseFit {
            technique_id,
            group,
            reasons: Vec::new(),
        });
        self.fits.fits.set(fits.collect());
    }

    /// The kinds of notice this account got, oldest first.
    pub fn told(&self, who: &Account) -> Vec<&'static str> {
        self.notices
            .notified
            .get()
            .into_iter()
            .filter(|(account, _)| *account == who.id)
            .map(|(_, notice)| notice.kind)
            .collect()
    }
}

pub async fn person() -> laravel::Result<Account> {
    Account::factory().create().await
}

pub async fn staff(permissions: &[Permission]) -> laravel::Result<Account> {
    let account = person().await?;
    for permission in permissions {
        create!(PermissionNode {
            subject_type: SubjectType::Account,
            subject_id: account.id,
            node: NodePattern::new(permission.node()),
            allowed: true,
        })
        .await?;
    }

    Ok(account)
}

pub async fn doctor() -> laravel::Result<Account> {
    let account = person().await?;
    create!(Doctor {
        account_id: account.id,
        max_patients: 10_i16
    })
    .await?;

    Ok(account)
}

pub async fn therapist(skill: TherapyType) -> laravel::Result<Account> {
    let account = person().await?;
    create!(Therapist {
        account_id: account.id,
        max_patients: 10_i16
    })
    .await?;
    create!(TherapistSkill {
        therapist_id: account.id,
        skill
    })
    .await?;

    Ok(account)
}

/// A patient who uses the application, in treatment for a stroke, examined and with a main doctor.
pub struct Treated {
    pub doctor: Account,
    pub patient: Patient,
    pub account: Account,
    pub episode: Uuid,
}

impl Treated {
    pub async fn new(clinic: &Clinic) -> laravel::Result<Self> {
        let doctor = doctor().await?;
        let account = person().await?;
        let patient = create!(Patient {
            account_id: account.id,
            created_by: doctor.id,
            profile_status: ProfileStatus::Active,
            first_name: "An",
            last_name: "Trần",
            contact_name: "Trần Bình",
        })
        .await?;
        let mut agreed = clinic.consents.agreed.get();
        agreed.push((patient.id, Purpose::AppAccount));
        clinic.consents.agreed.set(agreed);
        let episode = create!(TreatmentEpisode {
            patient_id: patient.id,
            condition_code: "I63",
            status: EpisodeStatus::Admitted,
            admitted_at: laravel::now(),
        })
        .await?
        .id;
        create!(Assignment {
            episode_id: episode,
            doctor_id: doctor.id,
            assign_role: AssignRole::Primary,
            created_by: doctor.id,
        })
        .await?;

        let treated = Self {
            doctor,
            patient,
            account,
            episode,
        };
        treated.examine(false).await?;

        Ok(treated)
    }

    /// The main doctor examines the patient again and finds them fit, unless a new stroke is suspected.
    pub async fn examine(&self, is_new_stroke_suspected: bool) -> laravel::Result<Uuid> {
        let earlier = ClinicalRecord::query()
            .filter(ClinicalRecord::episode_id.eq(self.episode))
            .count()
            .await?;
        let record = create!(ClinicalRecord {
            episode_id: self.episode,
            version_no: i32::try_from(earlier)? + 1,
            diagnosis: "Nhồi máu não",
            is_stroke: true,
            is_new_stroke_suspected: is_new_stroke_suspected,
            is_outpatient_fit: !is_new_stroke_suspected,
            created_by: self.doctor.id,
        })
        .await?;
        create!(Condition {
            episode_id: self.episode,
            clinical_record_id: record.id,
            clinical_stage: ClinicalStage::Spastic,
            clinical_stage_status: ClinicalStageStatus::Confirmed,
            confirmed_by: self.doctor.id,
            created_by: self.doctor.id,
        })
        .await?;

        Ok(record.id)
    }

    /// A draft with one suitable exercise for each technique, complete except for what a test takes out.
    pub async fn draft(&self, techniques: &[Uuid]) -> laravel::Result<Uuid> {
        let earlier = RoadmapVersion::query()
            .filter(RoadmapVersion::episode_id.eq(self.episode))
            .count()
            .await?;
        let record = ClinicalRecord::query()
            .filter(ClinicalRecord::episode_id.eq(self.episode))
            .order_by(ClinicalRecord::version_no.desc())
            .first_or_fail()
            .await?;
        let version = create!(RoadmapVersion {
            episode_id: self.episode,
            clinical_record_id: record.id,
            version_no: i32::try_from(earlier)? + 1,
            status: RoadmapVersionStatus::Draft,
            created_by: self.doctor.id,
        })
        .await?;
        for (position, technique) in (1..).zip(Technique::find_many(techniques).await?) {
            create!(RoadmapItem {
                roadmap_version_id: version.id,
                technique_id: technique.id,
                title: technique.name,
                dose: "10 phút",
                label: RoadmapItemLabel::New,
                sort_order: position,
                fit_group: ItemGroup::Suitable,
                origin: ItemOrigin::Doctor,
            })
            .await?;
        }

        Ok(version.id)
    }

    /// Drafts and approves a roadmap in which every technique is suitable.
    pub async fn approved(&self, clinic: &Clinic, techniques: &[Uuid]) -> laravel::Result<Uuid> {
        clinic.group(
            &techniques
                .iter()
                .map(|&id| (id, FitGroup::Suitable))
                .collect::<Vec<_>>(),
        );
        let version = self.draft(techniques).await?;
        self.approve(clinic, version).await?;

        Ok(version)
    }

    pub async fn approve(&self, clinic: &Clinic, version: Uuid) -> laravel::Result<()> {
        clinic
            .put(
                &self.doctor,
                &format!("/api/roadmap-versions/{version}/decision"),
                json!({ "approved": true }),
            )
            .await?
            .ok();

        Ok(())
    }

    pub async fn item(&self, version: Uuid, technique: Uuid) -> laravel::Result<RoadmapItem> {
        RoadmapItem::query()
            .filter(RoadmapItem::roadmap_version_id.eq(version) & RoadmapItem::technique_id.eq(technique))
            .first_or_fail()
            .await
    }

    /// Gives the patient a therapist, as an assignment made at the desk would.
    pub async fn assign(&self, therapist: &Account, skill: TherapyType) -> laravel::Result<()> {
        create!(Assignment {
            episode_id: self.episode,
            therapist_id: therapist.id,
            assign_role: AssignRole::Primary,
            skill: skill,
            created_by: self.doctor.id,
        })
        .await?;

        Ok(())
    }
}

pub async fn technique(name: &str) -> laravel::Result<Uuid> {
    let technique = create!(Technique {
        code: format!("KT-{}", laravel::str::random(6)),
        name: name,
        skill: TherapyType::Physical,
        is_active: true,
    })
    .await?;

    Ok(technique.id)
}

/// A published guideline and one section of it to cite.
pub async fn guideline() -> laravel::Result<(Document, Uuid)> {
    let document = create!(Document {
        curator_id: person().await?.id,
        code: "QĐ-3553",
        title: "Quy trình phục hồi chức năng",
        issued_by: "Bộ Y tế",
        effective_from: Date::constant(2026, 1, 1),
        status: DocumentStatus::Published,
        file_path: "guideline.pdf",
        file_hash: "a".repeat(64),
    })
    .await?;
    let section = create!(DocumentSection {
        document_id: document.id,
        view_level: "public",
        heading: "Quy trình 33",
        content: "…",
        sort_order: 1,
        status: "active",
    })
    .await?;

    Ok((document, section.id))
}
