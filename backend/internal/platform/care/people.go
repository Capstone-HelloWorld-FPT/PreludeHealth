package care

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/patient"
)

// AccountRef and PatientRef are only enough to recognise somebody.
type AccountRef struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
}

type PatientRef struct {
	ID          uuid.UUID `json:"id"`
	FullName    string    `json:"full_name"`
	DateOfBirth *string   `json:"date_of_birth" format:"date"`
}

func fullName(first string, middle *string, last string) string {
	if middle != nil && *middle != "" {
		first += " " + *middle
	}
	return strings.TrimSpace(first + " " + last)
}

func AccountName(a *ent.Account) string { return fullName(a.FirstName, a.MiddleName, a.LastName) }

func PatientName(p *ent.Patient) string { return fullName(p.FirstName, p.MiddleName, p.LastName) }

func ToPatientRef(p *ent.Patient) PatientRef {
	return PatientRef{ID: p.ID, FullName: PatientName(p), DateOfBirth: Day(p.DateOfBirth)}
}

func ToAccountRef(a *ent.Account) AccountRef { return AccountRef{ID: a.ID, FullName: AccountName(a)} }

// People are the names a list needs, loaded in at most two queries.
type People struct {
	accounts map[int64]AccountRef
	patients map[uuid.UUID]PatientRef
}

// LoadPeople skips the account 0, which stands for nobody.
func LoadPeople(ctx context.Context, db *ent.Client, accountIDs []int64, patientIDs []uuid.UUID) (People, error) {
	people := People{accounts: map[int64]AccountRef{}, patients: map[uuid.UUID]PatientRef{}}
	if len(accountIDs) == 0 && len(patientIDs) == 0 {
		return people, nil
	}
	accounts, err := db.Account.Query().Where(account.IDIn(accountIDs...)).All(ctx)
	if err != nil {
		return people, err
	}
	for _, a := range accounts {
		people.accounts[a.ID] = ToAccountRef(a)
	}
	if len(patientIDs) == 0 {
		return people, nil
	}
	patients, err := db.Patient.Query().Where(patient.IDIn(patientIDs...)).All(ctx)
	if err != nil {
		return people, err
	}
	for _, p := range patients {
		people.patients[p.ID] = ToPatientRef(p)
	}
	return people, nil
}

func (p People) Account(id int64) AccountRef { return p.accounts[id] }

func (p People) Patient(id uuid.UUID) PatientRef { return p.patients[id] }

func (p People) Optional(id *int64) *AccountRef {
	if id == nil {
		return nil
	}
	ref := p.accounts[*id]
	return &ref
}

func (p People) Name(id *int64) *string {
	person := p.Optional(id)
	if person == nil {
		return nil
	}
	return &person.FullName
}

// Or0 turns nobody into the zero ID, for Tell, LoadPeople and About.
func Or0[T any](id *T) (zero T) {
	if id == nil {
		return zero
	}
	return *id
}
