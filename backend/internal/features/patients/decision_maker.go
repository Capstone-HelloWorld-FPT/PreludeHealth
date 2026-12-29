package patients

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/capacityassessment"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/care"
)

type DecisionMakers struct {
	Clock func() time.Time
}

func (d DecisionMakers) For(ctx context.Context, db *ent.Client, patientID uuid.UUID) (care.DecisionMaker, error) {
	now := time.Now
	if d.Clock != nil {
		now = d.Clock
	}
	person, err := db.Patient.Get(ctx, patientID)
	if err != nil {
		return care.DecisionMaker{}, err
	}
	named, err := activeRepresentative(ctx, db, patientID)
	if err != nil {
		return care.DecisionMaker{}, err
	}
	assessment, err := latestAssessment(ctx, db, patientID)
	if err != nil {
		return care.DecisionMaker{}, err
	}
	return decisionMakerOf(person, named, assessment, care.DateOf(now())), nil
}

func activeRepresentative(ctx context.Context, db *ent.Client, patientID uuid.UUID) (*ent.Representative, error) {
	named, err := db.Representative.Query().
		Where(representative.PatientIDEQ(patientID), representative.EndedAtIsNil()).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return named, err
}

func latestAssessment(ctx context.Context, db *ent.Client, patientID uuid.UUID) (*ent.CapacityAssessment, error) {
	assessment, err := db.CapacityAssessment.Query().Where(capacityassessment.PatientIDEQ(patientID)).
		Order(ent.Desc(capacityassessment.FieldAssessedAt, capacityassessment.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return assessment, err
}

func decisionMakerOf(
	person *ent.Patient, named *ent.Representative, assessment *ent.CapacityAssessment, today time.Time,
) care.DecisionMaker {
	if isUnderAge(person, today) {
		if named != nil && mayRepresentChild(named) {
			return representedBy(named, isLegalForChild(named))
		}
		return withoutRepresentative(person, care.ClinicDecides)
	}

	if named != nil && isAppointedForAdult(person, named) {
		return representedBy(named, true)
	}
	if isCapacityPending(person, assessment) {
		maker := withoutRepresentative(person, care.NobodyDecidesYet)
		if named != nil {
			maker = representedBy(named, false)
		}
		maker.IsCapacityPending = true
		return maker
	}
	cannotDecide := assessment != nil && !assessment.CanDecide
	isNamedBeforeKinds := named != nil && named.Kind == nil && assessment == nil
	if named != nil && (cannotDecide || isNamedBeforeKinds) {
		return representedBy(named, false)
	}
	if cannotDecide {
		return withoutRepresentative(person, care.ClinicDecides)
	}
	return care.DecisionMaker{Kind: care.PatientDecides, MayConsentToData: true}
}

func representedBy(named *ent.Representative, mayConsentToData bool) care.DecisionMaker {
	return care.DecisionMaker{
		Kind: care.RepresentativeDecides, RepresentativeID: named.ID, MayConsentToData: mayConsentToData,
	}
}

func withoutRepresentative(person *ent.Patient, otherwise care.DecisionMakerKind) care.DecisionMaker {
	if hasRelative(person) {
		return care.DecisionMaker{Kind: care.TemporarySignerDecides}
	}
	return care.DecisionMaker{Kind: otherwise}
}

func hasRelative(person *ent.Patient) bool {
	isVolunteer := care.Or0(person.ContactKind) == patient.ContactKindVolunteer
	return person.ContactName != nil && !isVolunteer
}

func adultFrom(person *ent.Patient) time.Time {
	if person.DateOfBirth == nil {
		return time.Time{}
	}
	return person.DateOfBirth.AddDate(18, 0, 0)
}

func isUnderAge(person *ent.Patient, today time.Time) bool { return today.Before(adultFrom(person)) }

func isCapacityPending(person *ent.Patient, assessment *ent.CapacityAssessment) bool {
	if person.CapacityFlaggedAt != nil {
		return true
	}
	if hasRelative(person) && assessment == nil {
		return true
	}
	birthday := adultFrom(person)
	wasRegisteredAsChild := care.DateOf(person.CreatedAt).Before(birthday)
	isAssessedAsAdult := assessment != nil && !care.DateOf(assessment.AssessedAt).Before(birthday)
	return wasRegisteredAsChild && !isAssessedAsAdult
}

func mayRepresentChild(named *ent.Representative) bool {
	return named.Kind == nil || *named.Kind == representative.KindLegal || *named.Kind == representative.KindOrganization
}

func isLegalForChild(named *ent.Representative) bool {
	return care.Or0(named.PaperKind) == representative.PaperKindBirthCertificate || isAppointed(named)
}

func isAppointed(named *ent.Representative) bool {
	paper := care.Or0(named.PaperKind)
	return paper == representative.PaperKindCourtDecision || paper == representative.PaperKindGuardianshipDecision
}

func isAppointedForAdult(person *ent.Patient, named *ent.Representative) bool {
	return isAppointed(named) && !care.DateOf(named.CreatedAt).Before(adultFrom(person))
}
