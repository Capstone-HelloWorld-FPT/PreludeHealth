package treatment

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ConsentDTO struct {
	ID               uuid.UUID       `json:"id"`
	RoadmapVersionID uuid.UUID       `json:"roadmap_version_id"`
	ExplainedBy      care.AccountRef `json:"explained_by"`
	DecidedByKind    string          `json:"decided_by_kind" enum:"patient,representative,temporary_signer,clinic"`
	DecidedByName    string          `json:"decided_by_name"`
	Decision         string          `json:"decision" enum:"agreed,refused,withdrawn"`
	Method           string          `json:"method" enum:"paper,tablet,otp"`
	Reason           *string         `json:"reason"`
	DecidedAt        time.Time       `json:"decided_at"`
}

// toConsentDTO needs the explainer loaded.
func toConsentDTO(c *ent.TreatmentConsent) ConsentDTO {
	return ConsentDTO{
		ID: c.ID, RoadmapVersionID: c.RoadmapVersionID,
		ExplainedBy:   care.ToAccountRef(c.Edges.Explainer),
		DecidedByKind: string(c.DeciderKind), DecidedByName: c.DeciderName,
		Decision: string(c.Decision), Method: string(c.Method), Reason: c.Reason, DecidedAt: c.DecidedAt,
	}
}

type consentBody struct {
	TreatmentConsent ConsentDTO `json:"treatment_consent"`
}

type ConsentInput struct {
	rest.ID
	Body struct {
		ClientKey      uuid.UUID  `json:"client_key"`
		ExplainedByID  int64      `json:"explained_by_id" doc:"The main doctor"`
		Decision       string     `json:"decision" enum:"agreed,refused,withdrawn"`
		Method         string     `json:"method" enum:"paper,tablet,otp"`
		OTP            string     `json:"otp,omitempty" doc:"The code sent to the signer, for otp"`
		EvidenceFileID *uuid.UUID `json:"evidence_file_id,omitempty" doc:"The signed paper or signature, for paper and tablet"`
		DecidedByID    int64      `json:"decided_by_id,omitempty" doc:"Who decides for the clinic, when the patient can't and has nobody. Needs patients.treatment_consents.decide"`
		Reason         *string    `json:"reason,omitempty" nullable:"true"`
	}
}

func (f *Feature) recordConsent(ctx context.Context, acc *ent.Account, in *ConsentInput) (*rest.Body[consentBody], error) {
	actor, cs, _, err := f.openVersion(ctx, acc, in.ID.ID, approver,
		care.Party{Relation: care.Staff, Permission: rbac.TreatmentConsentsRecord})
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "treatment_consent.record", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeConsent(ctx, db, actor, cs, in)
	})
	if err != nil {
		return nil, err
	}
	consent, err := f.DB.TreatmentConsent.Query().Where(treatmentconsent.IDEQ(id)).WithExplainer().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(consentBody{toConsentDTO(consent)})
}

func (f *Feature) storeConsent(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ConsentInput) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	version, err := db.RoadmapVersion.Get(ctx, in.ID.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if version.Status != roadmapversion.StatusApproved {
		return uuid.Nil, rest.Refuse("roadmap_not_approved", "Chỉ có thể đồng ý điều trị với lộ trình đã duyệt.")
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if doctor == 0 || doctor != in.Body.ExplainedByID {
		return uuid.Nil, rest.Invalid("explained_by_id", "Bác sĩ chính là người giải thích điều trị.")
	}
	if err := cs.LockPatient(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := f.checkSignature(ctx, db, actor.Account.ID, cs, in); err != nil {
		return uuid.Nil, err
	}
	create := db.TreatmentConsent.Create().SetEpisodeID(cs.Episode.ID).SetRoadmapVersionID(version.ID).SetExplainedBy(doctor).
		SetDecision(treatmentconsent.Decision(in.Body.Decision)).SetMethod(treatmentconsent.Method(in.Body.Method)).
		SetNillableEvidenceFileID(in.Body.EvidenceFileID).SetNillableReason(in.Body.Reason).SetDecidedAt(f.Now())
	if err := f.setDecider(ctx, db, cs, in.Body.DecidedByID, create); err != nil {
		return uuid.Nil, err
	}
	consent, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "treatment_consent.recorded", "treatment_consent", consent.ID); err != nil {
		return uuid.Nil, err
	}
	if consent.DeciderKind == treatmentconsent.DeciderKindPatient {
		if err := f.FinishCalls(ctx, db, care.About{PatientID: cs.Patient.ID}, actor.Account.ID, calltask.KindSignAgain); err != nil {
			return uuid.Nil, err
		}
	}
	news := care.Notice{Type: "treatment_consent.recorded", Title: "Đồng ý điều trị", Body: "Đã ghi đồng ý điều trị. Mở ứng dụng để xem."}
	if !isAgreed(consent) {
		news.Body = "Người bệnh chưa đồng ý điều trị, không bắt đầu buổi tập. Mở ứng dụng để xem."
	}
	return consent.ID, f.tellStaff(ctx, db, cs, news)
}

// checkSignature: somebody present signs on paper or a tablet, which leaves a file; somebody away sends back a code.
func (f *Feature) checkSignature(ctx context.Context, db *ent.Client, accountID int64, cs *care.Case, in *ConsentInput) error {
	if in.Body.Method == "otp" {
		// Nobody checks a file sent along with a code, so none is kept.
		in.Body.EvidenceFileID = nil
		isRight, err := f.Consents.UseSigningCode(ctx, db, cs.Patient.ID, in.Body.OTP)
		if err == nil && !isRight {
			err = rest.Invalid("otp", "Mã xác minh không đúng hoặc đã hết hạn.")
		}
		return err
	}
	isSigned := false
	if in.Body.EvidenceFileID != nil {
		var err error
		if isSigned, err = f.Files.IsUsable(ctx, db, *in.Body.EvidenceFileID, "treatment_consent", accountID); err != nil {
			return err
		}
	}
	if !isSigned {
		return rest.Invalid("evidence_file_id", "Hãy đính kèm bản ký giấy hoặc chữ ký.")
	}
	return nil
}

// setDecider stores who decided by name, as it was at the time.
func (f *Feature) setDecider(ctx context.Context, db *ent.Client, cs *care.Case, decidedByID int64, create *ent.TreatmentConsentCreate) error {
	maker, err := f.DecisionMakers.For(ctx, db, cs.Patient.ID)
	if err != nil {
		return err
	}
	if maker.Kind == care.NobodyDecidesYet {
		return rest.Refuse("capacity_pending", "Bác sĩ cần đánh giá khả năng tự quyết của người bệnh trước.")
	}
	create.SetDeciderKind(treatmentconsent.DeciderKind(maker.Kind))
	switch maker.Kind {
	case care.RepresentativeDecides:
		person, err := db.Representative.Get(ctx, maker.RepresentativeID)
		if err != nil {
			return err
		}
		create.SetRepresentativeID(person.ID).SetDeciderName(person.FullName)
	case care.TemporarySignerDecides:
		name := ""
		if cs.Patient.ContactName != nil {
			name = *cs.Patient.ContactName
		}
		create.SetDeciderName(name)
	case care.ClinicDecides:
		decider, err := db.Account.Query().Where(account.IDEQ(decidedByID), account.StatusEQ(account.StatusActive)).Only(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return err
		}
		mayDecide := false
		// Nobody decides for the clinic about themselves.
		if err == nil && decidedByID != care.Or0(cs.Patient.AccountID) {
			if mayDecide, err = f.Checker.In(db).Can(ctx, decider, rbac.TreatmentConsentsDecide, rbac.Global()); err != nil {
				return err
			}
		}
		if !mayDecide {
			return rest.Invalid("decided_by_id", "Hãy chọn người có quyền quyết định thay cho người bệnh không thể tự quyết.")
		}
		create.SetDeciderAccountID(decider.ID).SetDeciderName(care.AccountName(decider))
	default:
		create.SetDeciderName(care.PatientName(cs.Patient))
	}
	return nil
}

// latestConsent is the latest decision about this version, or an earlier one it adds nothing to. Nil without any.
func latestConsent(ctx context.Context, db *ent.Client, version *ent.RoadmapVersion) (*ent.TreatmentConsent, error) {
	root := version.ID
	if version.ConsentRootID != nil {
		root = *version.ConsentRootID
	}
	consent, err := db.TreatmentConsent.Query().
		Where(treatmentconsent.HasRoadmapVersionWith(roadmapversion.Or(roadmapversion.IDEQ(root), roadmapversion.ConsentRootIDEQ(root)))).
		Order(ent.Desc(treatmentconsent.FieldDecidedAt, treatmentconsent.FieldID)).WithExplainer().First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return consent, err
}

func (f *Feature) isInForce(ctx context.Context, db *ent.Client, patientID uuid.UUID, consent *ent.TreatmentConsent) (bool, error) {
	if !isAgreed(consent) || consent.DeciderKind == treatmentconsent.DeciderKindPatient {
		return isAgreed(consent), nil
	}
	maker, err := f.DecisionMakers.For(ctx, db, patientID)
	return maker.Kind != care.PatientDecides, err
}

func isAgreed(consent *ent.TreatmentConsent) bool {
	return consent != nil && consent.Decision == treatmentconsent.DecisionAgreed
}
