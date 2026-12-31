package staffing

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

// slotsShown is enough to choose from on one screen.
const slotsShown = 5

type CandidateDTO struct {
	Therapist    care.AccountRef `json:"therapist"`
	IsWorkingNow bool            `json:"is_working_now"`
	NextSlots    []SlotDTO       `json:"next_slots" doc:"The first free ones. May be empty for an assessment, which a therapist at work can do at once"`
}

type SlotDTO struct {
	ShiftID    uuid.UUID `json:"shift_id"`
	StartsAt   time.Time `json:"starts_at"`
	EndsAt     time.Time `json:"ends_at"`
	FreePlaces int       `json:"free_places"`
}

type candidatesBody struct {
	Candidates []CandidateDTO `json:"candidates" doc:"The preferred therapist first"`
}

// assigner is the one party the clinic lets assign therapists; the other one is refused.
func (f *Feature) assigner(ctx context.Context) (care.Party, error) {
	who, err := settings.Word(ctx, f.DB, "therapist_assigned_by")
	if who == "main_doctor" {
		return orderer, err
	}
	return care.Party{Relation: care.Staff, Permission: rbac.AppointmentsStaffAssign}, err
}

func (f *Feature) openToAssign(ctx context.Context, acc *ent.Account, orderID uuid.UUID) (care.Actor, *care.Case, *ent.TherapyOrder, error) {
	party, err := f.assigner(ctx)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	return f.openOrder(ctx, acc, orderID, party)
}

func (f *Feature) listCandidates(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[candidatesBody], error) {
	_, cs, order, err := f.openToAssign(ctx, acc, in.ID)
	if err != nil {
		return nil, err
	}
	candidates, err := f.candidatesFor(ctx, f.DB, order, cs.Patient)
	if err != nil {
		return nil, err
	}
	return rest.OK(candidatesBody{candidates})
}

// skilledFor matches the active therapists with the order's skill. Never the patient.
func skilledFor(order *ent.TherapyOrder, patient *ent.Patient) predicate.TherapistSkill {
	return therapistskill.And(
		therapistskill.SkillEQ(therapistskill.Skill(order.Skill)), therapistskill.TherapistIDNEQ(care.Or0(patient.AccountID)),
		therapistskill.HasTherapistWith(care.WorksHere()),
	)
}

// availabilityFor says when the therapist could take the order: in a free slot of a confirmed shift or, to score a patient
// who is here now, at once during their shift.
func (f *Feature) availabilityFor(
	ctx context.Context, db *ent.Client, order *ent.TherapyOrder, therapistID int64, limit int,
) (isAvailable, isWorkingNow bool, slots []care.Slot, err error) {
	slots, err = f.Shifts.NextFree(ctx, db, therapistID, f.Now(), limit)
	if err != nil {
		return false, false, nil, err
	}
	isWorkingNow, err = f.Shifts.IsWorking(ctx, db, therapistID, f.Now())
	if err != nil {
		return false, false, nil, err
	}
	canStartNow := isWorkingNow && order.Kind == therapyorder.KindAssessment
	return len(slots) > 0 || canStartNow, isWorkingNow, slots, nil
}

// candidatesFor returns the therapists with the skill who are available for the order.
func (f *Feature) candidatesFor(ctx context.Context, db *ent.Client, order *ent.TherapyOrder, patient *ent.Patient) ([]CandidateDTO, error) {
	skilled, err := db.TherapistSkill.Query().
		Where(skilledFor(order, patient), therapistskill.HasTherapistWith(care.RegisteredOn(f.Today()))).
		Order(ent.Asc(therapistskill.FieldTherapistID)).WithTherapist().All(ctx)
	if err != nil {
		return nil, err
	}
	candidates := []CandidateDTO{}
	for _, row := range skilled {
		therapist := row.Edges.Therapist
		isAvailable, isWorkingNow, slots, err := f.availabilityFor(ctx, db, order, therapist.ID, slotsShown)
		if err != nil {
			return nil, err
		}
		if !isAvailable {
			continue
		}
		candidate := CandidateDTO{
			Therapist: care.ToAccountRef(therapist), IsWorkingNow: isWorkingNow, NextSlots: []SlotDTO{},
		}
		for _, slot := range slots {
			candidate.NextSlots = append(candidate.NextSlots, SlotDTO{slot.ShiftID, slot.StartsAt, slot.EndsAt, slot.Places})
		}
		if therapist.ID == care.Or0(order.PreferredTherapistID) {
			candidates = slices.Insert(candidates, 0, candidate)
		} else {
			candidates = append(candidates, candidate)
		}
	}
	return candidates, nil
}

// requireCandidate wants the same of one therapist somebody chose.
func (f *Feature) requireCandidate(ctx context.Context, db *ent.Client, order *ent.TherapyOrder, patient *ent.Patient, therapistID int64) error {
	isSkilled, err := db.TherapistSkill.Query().Where(skilledFor(order, patient), therapistskill.TherapistIDEQ(therapistID)).Exist(ctx)
	if err != nil {
		return err
	}
	if !isSkilled {
		return rest.Invalid("therapist_id", "Kỹ thuật viên này không thể nhận chỉ định này.")
	}
	if err := care.RequireRegistration(ctx, db, therapistID, f.Today()); err != nil {
		return err
	}
	isAvailable, _, _, err := f.availabilityFor(ctx, db, order, therapistID, 1)
	if err == nil && !isAvailable {
		err = rest.Refuse("shift_not_confirmed", "Kỹ thuật viên này không có khung giờ trống trong ca làm việc đã chốt.")
	}
	return err
}

type AssignInput struct {
	rest.ID
	Body struct {
		TherapistID int64 `json:"therapist_id"`
	}
}

func (f *Feature) assignTherapist(ctx context.Context, acc *ent.Account, in *AssignInput) (*rest.Body[orderBody], error) {
	actor, cs, _, err := f.openToAssign(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	therapistID := in.Body.TherapistID
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		order, err := db.TherapyOrder.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		current, err := care.OpenAssignment(ctx, db, order)
		if err != nil {
			return err
		}
		isTheirs := current != nil && *current.TherapistID == therapistID
		switch {
		case order.Status == therapyorder.StatusAssigned && isTheirs:
			return nil
		case order.Status != therapyorder.StatusWaiting && order.Status != therapyorder.StatusAssigned:
			return rest.Refuse("wrong_state", "Chỉ định này đã kết thúc.")
		case current != nil && !isTheirs:
			return rest.Refuse("already_assigned", "Đã có kỹ thuật viên khác phụ trách chuyên môn này. Hãy chuyển giao thay vì gán mới.")
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		if err := f.requireCandidate(ctx, db, order, cs.Patient, therapistID); err != nil {
			return err
		}
		if current == nil {
			if err := f.beginAssignment(ctx, db, actor, cs, order, therapistID, f.Now()); err != nil {
				return err
			}
		}
		if err := order.Update().SetStatus(therapyorder.StatusAssigned).Exec(ctx); err != nil {
			return err
		}
		return f.tellAboutTherapist(ctx, db, cs, therapistID)
	})
	if err != nil {
		return nil, err
	}
	return f.showOrder(ctx, acc, in.ID.ID)
}

type TherapistChangeRequestInput struct {
	rest.ID
	Body struct {
		Reason string `json:"reason" minLength:"1" pattern:"\\S"`
	}
}

func (f *Feature) requestTherapistChange(ctx context.Context, acc *ent.Account, in *TherapistChangeRequestInput) (*rest.Body[orderBody], error) {
	actor, cs, _, err := f.openOrder(ctx, acc, in.ID.ID, orderer)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		who, err := settings.Word(ctx, db, "therapist_assigned_by")
		if err != nil {
			return err
		}
		if who == "main_doctor" {
			return rest.Refuse("wrong_state", "Bạn có thể tự đổi kỹ thuật viên, không cần gửi yêu cầu.")
		}
		order, err := db.TherapyOrder.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		if order.Status == therapyorder.StatusWaiting {
			return rest.Refuse("wrong_state", "Chỉ định này hiện chưa có kỹ thuật viên.")
		}
		if order.Status != therapyorder.StatusAssigned {
			return rest.Refuse("wrong_state", "Chỉ định này đã kết thúc.")
		}
		current, err := requireAssigned(ctx, db, order)
		if err != nil {
			return err
		}
		if current.ChangeRequestReason != nil && *current.ChangeRequestReason == in.Body.Reason {
			return nil
		}
		err = current.Update().
			SetChangeRequestedAt(f.Now()).
			SetChangeRequestReason(in.Body.Reason).
			SetChangeRequestedBy(acc.ID).
			Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "therapist_change.requested", "therapy_order", order.ID); err != nil {
			return err
		}
		return f.TellHolders(ctx, db, care.Notice{
			Type:  "therapist.change_requested",
			Title: "Yêu cầu đổi KTV",
			Body:  "Bác sĩ chính đề nghị đổi KTV phụ trách cho một chỉ định. Mở ứng dụng để xem.",
		}, rbac.AppointmentsStaffAssign)
	})
	if err != nil {
		return nil, err
	}
	return f.showOrder(ctx, acc, in.ID.ID)
}

type ChangeTherapistInput struct {
	rest.ID
	Body struct {
		ClientKey   uuid.UUID `json:"client_key"`
		TherapistID int64     `json:"therapist_id"`
		Reason      string    `json:"reason" minLength:"1" pattern:"\\S"`
	}
}

func (f *Feature) changeTherapist(ctx context.Context, acc *ent.Account, in *ChangeTherapistInput) (*rest.Body[orderBody], error) {
	actor, cs, _, err := f.openToAssign(ctx, acc, in.ID.ID)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "therapist.change", func(db *ent.Client) (uuid.UUID, error) {
		return in.ID.ID, f.replaceTherapist(ctx, db, actor, cs, in)
	})
	if err != nil {
		return nil, err
	}
	return f.showOrder(ctx, acc, id)
}

func (f *Feature) replaceTherapist(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ChangeTherapistInput) error {
	if err := cs.Lock(ctx, db); err != nil {
		return err
	}
	if err := cs.RequireActive(); err != nil {
		return err
	}
	order, err := db.TherapyOrder.Get(ctx, in.ID.ID)
	if err != nil {
		return err
	}
	current, err := requireAssigned(ctx, db, order)
	if err != nil {
		return err
	}
	if *current.TherapistID == in.Body.TherapistID {
		return rest.Invalid("therapist_id", "Kỹ thuật viên này đang phụ trách rồi.")
	}
	if current.HandoverNote == nil {
		return errNoHandover()
	}
	if err := f.requireCandidate(ctx, db, order, cs.Patient, in.Body.TherapistID); err != nil {
		return err
	}
	now := f.Now()
	if err := f.endAssignment(ctx, db, actor, cs, current, now, in.Body.Reason); err != nil {
		return err
	}
	if err := f.beginAssignment(ctx, db, actor, cs, order, in.Body.TherapistID, now); err != nil {
		return err
	}
	if err := f.rebookSessions(ctx, db, cs, order, *current.TherapistID); err != nil {
		return err
	}
	return f.tellAboutTherapist(ctx, db, cs, in.Body.TherapistID)
}

func errNoHandover() error {
	return rest.Refuse("handover_required", "Chưa có ghi chú bàn giao.")
}

func requireAssigned(ctx context.Context, db *ent.Client, order *ent.TherapyOrder) (*ent.Assignment, error) {
	current, err := care.OpenAssignment(ctx, db, order)
	if err == nil && current == nil {
		err = rest.Refuse("wrong_state", "Chỉ định này hiện chưa có kỹ thuật viên.")
	}
	return current, err
}

// rebookSessions: sessions sit in the leaving therapist's shifts. None is cancelled; the reception finds each a new time.
func (f *Feature) rebookSessions(ctx context.Context, db *ent.Client, cs *care.Case, order *ent.TherapyOrder, leavingID int64) error {
	orders, err := db.TherapyOrder.Query().Where(
		therapyorder.EpisodeIDEQ(order.EpisodeID), therapyorder.SkillEQ(order.Skill), therapyorder.KindEQ(order.Kind),
	).IDs(ctx)
	if err != nil {
		return err
	}
	sessions, err := f.Bookings.UpcomingSessions(ctx, db, orders...)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.TherapistID != leavingID {
			continue
		}
		if err := f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindRebook, care.About{SessionID: session.ID}); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) beginAssignment(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, order *ent.TherapyOrder, therapistID int64, at time.Time,
) error {
	created, err := db.Assignment.Create().SetEpisodeID(cs.Episode.ID).SetTherapistID(therapistID).SetOrderID(order.ID).
		SetSkill(assignment.Skill(order.Skill)).SetIsAssessmentOnly(order.Kind == therapyorder.KindAssessment).
		SetStartedAt(at).SetCreatedBy(actor.Account.ID).Save(ctx)
	if err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "assignment.started", "assignment", created.ID)
}

// endUnlessStillNeeded ends the assignment behind an order that just ended, and returns it. The same therapist may have
// another order of this kind and skill for the patient; then nothing ends.
func (f *Feature) endUnlessStillNeeded(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, order *ent.TherapyOrder, reason string,
) (*ent.Assignment, error) {
	isStillNeeded, err := db.TherapyOrder.Query().Where(
		therapyorder.EpisodeIDEQ(order.EpisodeID), therapyorder.SkillEQ(order.Skill), therapyorder.KindEQ(order.Kind),
		therapyorder.StatusEQ(therapyorder.StatusAssigned),
	).Exist(ctx)
	if err != nil || isStillNeeded {
		return nil, err
	}
	responsible, err := care.OpenAssignment(ctx, db, order)
	if err != nil || responsible == nil {
		return nil, err
	}
	return responsible, f.endAssignment(ctx, db, actor, cs, responsible, f.Now(), reason)
}

// endAssignment takes the therapist's access away in the same transaction.
func (f *Feature) endAssignment(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, a *ent.Assignment, at time.Time, reason string,
) error {
	if err := a.Update().SetEndedAt(at).SetEndReason(reason).Exec(ctx); err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "assignment.ended", "assignment", a.ID)
}

func (f *Feature) tellAboutTherapist(ctx context.Context, db *ent.Client, cs *care.Case, therapistID int64) error {
	err := f.Tell(ctx, db, care.Notice{
		Type: "therapist.assigned", Title: "Người bệnh mới",
		Body: "Bạn được phân công một người bệnh. Mở ứng dụng để xem chỉ định và bàn giao.",
	}, therapistID)
	if err != nil {
		return err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	news := care.Notice{Type: "therapist.changed", Title: "Đã xếp KTV", Body: "KTV phụ trách đã được xếp. Mở ứng dụng để xem."}
	if err := f.Tell(ctx, db, news, doctor); err != nil {
		return err
	}
	return f.TellOrCall(ctx, db, cs.Patient, news, false, calltask.KindTellChange, care.About{EpisodeID: cs.Episode.ID})
}

type handoverBody struct {
	HandoverNote *string `json:"handover_note"`
}

// openHandover opens the note about an order to the main doctor and to the therapists who do that kind of work.
func (f *Feature) openHandover(
	ctx context.Context, acc *ent.Account, orderID uuid.UUID, permission rbac.Permission,
) (care.Actor, *care.Case, *ent.TherapyOrder, error) {
	order, err := f.DB.TherapyOrder.Get(ctx, orderID)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	therapist := care.Therapist
	if order.Kind == therapyorder.KindAssessment {
		therapist = care.AssessingTherapist
	}
	return f.openOrder(ctx, acc, orderID,
		care.Party{Relation: care.MainDoctor, Permission: permission}, care.Party{Relation: therapist, Permission: permission})
}

// readTherapistHandover shows what the previous therapist left, or the note being written.
func (f *Feature) readTherapistHandover(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[handoverBody], error) {
	actor, cs, order, err := f.openHandover(ctx, acc, in.ID, rbac.RoadmapsView)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "therapy_order", in.ID); err != nil {
		return nil, err
	}
	current, err := care.OpenAssignment(ctx, f.DB, order)
	if err != nil {
		return nil, err
	}
	if current != nil && current.HandoverNote != nil {
		return rest.OK(handoverBody{current.HandoverNote})
	}
	previous, err := f.DB.Assignment.Query().Where(
		assignment.EpisodeIDEQ(order.EpisodeID), assignment.SkillEQ(assignment.Skill(order.Skill)),
		assignment.IsAssessmentOnlyEQ(order.Kind == therapyorder.KindAssessment),
		assignment.EndedAtNotNil(), assignment.HandoverNoteNotNil(),
	).Order(ent.Desc(assignment.FieldEndedAt)).First(ctx)
	if ent.IsNotFound(err) {
		return rest.OK(handoverBody{})
	}
	if err != nil {
		return nil, err
	}
	return rest.OK(handoverBody{previous.HandoverNote})
}

// writeTherapistHandover: the leaving therapist writes it, or the main doctor when they can't.
func (f *Feature) writeTherapistHandover(ctx context.Context, acc *ent.Account, in *HandoverInput) (*struct{}, error) {
	actor, cs, _, err := f.openHandover(ctx, acc, in.ID.ID, rbac.HandoversWrite)
	if err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		order, err := db.TherapyOrder.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		current, err := requireAssigned(ctx, db, order)
		if err != nil {
			return err
		}
		if !actor.Is(care.MainDoctor) && *current.TherapistID != acc.ID {
			return rbac.ErrForbidden
		}
		if current.HandoverNote != nil && *current.HandoverNote == in.Body.HandoverNote {
			return nil
		}
		if err := current.Update().SetHandoverNote(in.Body.HandoverNote).Exec(ctx); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "therapist_handover.written", "therapy_order", order.ID)
	})
}
