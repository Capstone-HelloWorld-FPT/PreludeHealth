package bookings

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/slotwaitlistentry"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

const (
	waitsForVisit   = slotwaitlistentry.KindVisit
	waitsForSession = slotwaitlistentry.KindTherapySession
)

type EntryDTO struct {
	ID          uuid.UUID       `json:"id"`
	Patient     care.PatientRef `json:"patient"`
	Kind        string          `json:"kind" enum:"visit,therapy_session"`
	WantedFrom  string          `json:"wanted_from" format:"date"`
	WantedUntil string          `json:"wanted_until" format:"date"`
	CreatedAt   time.Time       `json:"created_at"`
}

// toEntryDTO needs the patient loaded.
func toEntryDTO(e *ent.SlotWaitlistEntry) EntryDTO {
	return EntryDTO{
		ID: e.ID, Patient: care.ToPatientRef(e.Edges.Patient), Kind: string(e.Kind),
		WantedFrom: e.WantedFrom.Format(time.DateOnly), WantedUntil: e.WantedUntil.Format(time.DateOnly), CreatedAt: e.CreatedAt,
	}
}

type entriesBody struct {
	Entries []EntryDTO `json:"entries" doc:"First come first"`
}

type entryBody struct {
	Entry EntryDTO `json:"entry"`
}

// stillWaiting is everybody waiting for a day that isn't over, first come first.
func (f *Feature) stillWaiting(db *ent.Client) *ent.SlotWaitlistEntryQuery {
	return db.SlotWaitlistEntry.Query().
		Where(slotwaitlistentry.EndedAtIsNil(), slotwaitlistentry.WantedUntilGTE(f.Today())).
		Order(ent.Asc(slotwaitlistentry.FieldID))
}

func (f *Feature) listWaiting(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[entriesBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AppointmentsManage); err != nil {
		return nil, err
	}
	rows, err := f.stillWaiting(f.DB).WithPatient().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EntryDTO, len(rows))
	for i, row := range rows {
		out[i] = toEntryDTO(row)
	}
	return rest.OK(entriesBody{out})
}

type JoinInput struct {
	Body struct {
		ClientKey   uuid.UUID `json:"client_key"`
		PatientID   uuid.UUID `json:"patient_id"`
		Kind        string    `json:"kind" enum:"visit,therapy_session"`
		WantedFrom  string    `json:"wanted_from" format:"date"`
		WantedUntil string    `json:"wanted_until" format:"date"`
	}
}

func (f *Feature) joinWaitlist(ctx context.Context, acc *ent.Account, in *JoinInput) (*rest.Body[entryBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.Body.PatientID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID, reception, decider)
	if err != nil {
		return nil, err
	}
	from, until := care.ParseDay(in.Body.WantedFrom), care.ParseDay(in.Body.WantedUntil)
	if until.Before(from) || until.Before(f.Today()) {
		return nil, rest.Invalid("wanted_until", "Hãy chọn ngày kết thúc chưa qua và sau ngày bắt đầu.")
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "slot_waitlist.join", func(db *ent.Client) (uuid.UUID, error) {
		entry, err := db.SlotWaitlistEntry.Create().SetPatientID(person.ID).SetKind(slotwaitlistentry.Kind(in.Body.Kind)).
			SetWantedFrom(from).SetWantedUntil(until).SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		return entry.ID, f.Log(ctx, db, actor, &care.Case{Patient: person}, "slot_waitlist.joined", "slot_waitlist_entry", entry.ID)
	})
	if err != nil {
		return nil, err
	}
	entry, err := f.DB.SlotWaitlistEntry.Query().Where(slotwaitlistentry.IDEQ(id)).WithPatient().Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(entryBody{toEntryDTO(entry)})
}

func (f *Feature) leaveWaitlist(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	entry, err := f.DB.SlotWaitlistEntry.Query().Where(slotwaitlistentry.IDEQ(in.ID)).WithPatient().Only(ctx)
	if err != nil {
		return nil, err
	}
	person := entry.Edges.Patient
	actor, err := f.Require(ctx, acc, person, "slot_waitlist_entry", in.ID, reception, decider)
	if err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		left, err := db.SlotWaitlistEntry.Update().Where(slotwaitlistentry.IDEQ(in.ID), slotwaitlistentry.EndedAtIsNil()).
			SetEndedAt(f.Now()).Save(ctx)
		if err != nil || left == 0 {
			return err
		}
		return f.Log(ctx, db, actor, &care.Case{Patient: person}, "slot_waitlist.left", "slot_waitlist_entry", in.ID)
	})
}

// offerSlot: a booking left its slot, so the reception phones whoever waits for that day with the same doctor or
// therapist. Nobody is phoned when the slot went away with its shift.
func (f *Feature) offerSlot(
	ctx context.Context, db *ent.Client, kind slotwaitlistentry.Kind, shiftID uuid.UUID, staffID int64, startsAt time.Time, leftBy uuid.UUID,
) error {
	if !startsAt.After(f.Now()) {
		return nil
	}
	isOpen, err := db.Shift.Query().Where(
		shift.IDEQ(shiftID), shift.ConfirmedAtNotNil(), shift.CancelledAtIsNil(), shift.HasAccountWith(care.WorksHere()),
	).Exist(ctx)
	if err != nil || !isOpen {
		return err
	}
	treatedBy := care.TreatsAsDoctor(staffID)
	if kind == waitsForSession {
		treatedBy = treatmentepisode.Or(care.TreatsAsTherapist(staffID), care.AssessesAsTherapist(staffID))
	}
	treated, err := db.TreatmentEpisode.Query().Where(treatedBy).QueryPatient().Where(patient.IDNEQ(leftBy)).IDs(ctx)
	if err != nil {
		return err
	}
	day := care.DateOf(startsAt)
	waiting, err := f.stillWaiting(db).Where(
		slotwaitlistentry.KindEQ(kind), slotwaitlistentry.PatientIDIn(treated...),
		slotwaitlistentry.WantedFromLTE(day), slotwaitlistentry.WantedUntilGTE(day),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, entry := range waiting {
		if err := f.AskToCall(ctx, db, entry.PatientID, calltask.KindSlotFree, care.About{}); err != nil {
			return err
		}
	}
	return nil
}
