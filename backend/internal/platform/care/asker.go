package care

import (
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/rbac"
)

type Audience string

const (
	WorkAudience     Audience = "work"
	PersonalAudience Audience = "personal"
)

type Unshared string

const (
	NotAgreed Unshared = "not_agreed"
	NotShared Unshared = "not_shared"
)

var everyGroup = []Group{ScheduleGroup, RoadmapGroup, ProgressGroup, RecordGroup, AskAIGroup}

type AskedAbout struct {
	Patient  *ent.Patient
	Relation Relation
	Groups   []Group
}

type Asker struct {
	Account  *ent.Account
	Audience Audience
	About    []AskedAbout
}

func (a Asker) Find(patientID uuid.UUID) (AskedAbout, bool) {
	at := slices.IndexFunc(a.About, func(about AskedAbout) bool { return about.Patient.ID == patientID })
	if at < 0 {
		return AskedAbout{}, false
	}
	return a.About[at], true
}

func (c *Clinic) AskerOf(ctx context.Context, acc *ent.Account, wanted Audience) (Asker, error) {
	about, err := c.askedAbout(ctx, acc)
	if err != nil {
		return Asker{}, err
	}
	isStaff, err := c.Holds(ctx, acc, allPermissionsButAsking()...)
	if err != nil {
		return Asker{}, err
	}

	isPatientSide := len(about) > 0
	isPersonal := isPatientSide && (wanted == PersonalAudience || !isStaff)
	if isPersonal {
		return Asker{Account: acc, Audience: PersonalAudience, About: about}, nil
	}
	return Asker{Account: acc, Audience: WorkAudience}, nil
}

func allPermissionsButAsking() []rbac.Permission {
	return slices.DeleteFunc(rbac.All(), func(permission rbac.Permission) bool { return permission == rbac.GuidelinesAsk })
}

func (c *Clinic) askedAbout(ctx context.Context, acc *ent.Account) ([]AskedAbout, error) {
	var about []AskedAbout
	isListed := func(patientID uuid.UUID) bool {
		_, found := Asker{About: about}.Find(patientID)
		return found
	}

	own, err := c.DB.Patient.Query().Where(patient.AccountIDEQ(acc.ID)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, person := range own {
		about = append(about, AskedAbout{Patient: person, Relation: Patient, Groups: everyGroup})
	}

	represented, err := c.DB.Representative.Query().
		Where(representative.AccountIDEQ(acc.ID), representative.EndedAtIsNil()).WithPatient().All(ctx)
	if err != nil {
		return nil, err
	}
	for _, named := range represented {
		person := named.Edges.Patient
		deciderID, _, err := c.decider(ctx, c.DB, person)
		if err != nil {
			return nil, err
		}
		if deciderID == acc.ID && !isListed(person.ID) {
			about = append(about, AskedAbout{Patient: person, Relation: Decider, Groups: everyGroup})
		}
	}

	links, err := c.Caregivers.LinksOf(ctx, c.DB, acc.ID)
	if err != nil {
		return nil, err
	}
	for _, link := range links {
		if isListed(link.PatientID) {
			continue
		}
		person, err := c.DB.Patient.Get(ctx, link.PatientID)
		if err != nil {
			return nil, err
		}
		about = append(about, AskedAbout{Patient: person, Relation: Caregiver, Groups: link.Groups})
	}
	return about, nil
}

func (c *Clinic) WhyNotAbout(ctx context.Context, about AskedAbout) Unshared {
	if about.Relation != Caregiver {
		if !c.usesAppAndAgreedToChat(ctx, about.Patient.ID) {
			return NotAgreed
		}
		return ""
	}
	if !c.hasAgreed(ctx, about.Patient.ID, ChatPurpose) || !c.hasAgreed(ctx, about.Patient.ID, SharingPurpose) {
		return NotAgreed
	}
	if !slices.Contains(about.Groups, AskAIGroup) {
		return NotShared
	}
	return ""
}

func (c *Clinic) MayAskGenerally(ctx context.Context, asker Asker) bool {
	if asker.Audience == WorkAudience {
		return true
	}
	isThePatient := func(about AskedAbout) bool { return about.Relation == Patient }
	isARelative := func(about AskedAbout) bool { return about.Relation == Caregiver }
	if at := slices.IndexFunc(asker.About, isThePatient); at >= 0 {
		return c.usesAppAndAgreedToChat(ctx, asker.About[at].Patient.ID)
	}
	if slices.ContainsFunc(asker.About, isARelative) {
		return true
	}
	return slices.ContainsFunc(asker.About, func(about AskedAbout) bool {
		return c.usesAppAndAgreedToChat(ctx, about.Patient.ID)
	})
}

func (c *Clinic) usesAppAndAgreedToChat(ctx context.Context, patientID uuid.UUID) bool {
	usesApp, err := c.Consents.UsesApp(ctx, c.DB, patientID)
	if err != nil {
		slog.WarnContext(ctx, "nobody could say whether the patient uses the application", "err", err)
		return false
	}
	return usesApp && c.hasAgreed(ctx, patientID, ChatPurpose)
}

func (c *Clinic) hasAgreed(ctx context.Context, patientID uuid.UUID, purpose Purpose) bool {
	agreed, err := c.Consents.Agrees(ctx, c.DB, patientID, purpose)
	if err != nil {
		slog.WarnContext(ctx, "nobody could say whether the patient agreed", "purpose", purpose, "err", err)
		return false
	}
	return agreed
}

func (a Asker) Actor(about AskedAbout) Actor {
	return Actor{Account: a.Account, Party: Party{Relation: about.Relation}, role: string(about.Relation)}
}
