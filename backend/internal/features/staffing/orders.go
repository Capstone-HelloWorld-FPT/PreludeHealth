package staffing

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type TherapistChangeRequestDTO struct {
	Reason      string          `json:"reason"`
	RequestedBy care.AccountRef `json:"requested_by"`
	RequestedAt time.Time       `json:"requested_at"`
}

type OrderDTO struct {
	ID                     uuid.UUID                  `json:"id"`
	EpisodeID              uuid.UUID                  `json:"episode_id"`
	Patient                care.PatientRef            `json:"patient"`
	Kind                   string                     `json:"kind" enum:"therapy,assessment"`
	Skill                  string                     `json:"skill" enum:"physical,occupational,speech"`
	SessionCount           *int                       `json:"session_count"`
	PreferredTherapist     *care.AccountRef           `json:"preferred_therapist"`
	Status                 string                     `json:"status" enum:"waiting,assigned,completed,cancelled"`
	Therapist              *care.AccountRef           `json:"therapist" doc:"Responsible now, or when the order ended"`
	Doctor                 care.AccountRef            `json:"doctor" doc:"Who gave the order"`
	CreatedAt              time.Time                  `json:"created_at"`
	AssignedAt             *time.Time                 `json:"assigned_at" doc:"When the therapist above was given the order"`
	EndedAt                *time.Time                 `json:"ended_at" doc:"When it was completed or cancelled"`
	TherapistChangeRequest *TherapistChangeRequestDTO `json:"therapist_change_request" doc:"The main doctor's request for another therapist, while the assignment is open"`
}

func withOrderPatient(q *ent.TherapyOrderQuery) *ent.TherapyOrderQuery {
	return q.WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() })
}

func hasOpenChangeRequest(order *ent.TherapyOrder, a *ent.Assignment) bool {
	return order.Status == therapyorder.StatusAssigned && a != nil && a.EndedAt == nil && a.ChangeRequestedAt != nil
}

// changeRequestVisibility says which episodes' therapist-change requests this caller may read: a holder of
// appointments.staff.assign sees every one while therapist_assigned_by is receptionist; a main doctor sees their own
// patients'; everyone else sees none.
func (f *Feature) changeRequestVisibility(
	ctx context.Context, acc *ent.Account, episodes []uuid.UUID,
) (all bool, ofEpisode map[uuid.UUID]bool, err error) {
	if len(episodes) == 0 {
		return false, nil, nil
	}
	mayAssign, err := f.Holds(ctx, acc, rbac.AppointmentsStaffAssign)
	if err != nil {
		return false, nil, err
	}
	if mayAssign {
		who, err := settings.Word(ctx, f.DB, "therapist_assigned_by")
		if err != nil {
			return false, nil, err
		}
		if who == "receptionist" {
			return true, nil, nil
		}
	}
	var ids []uuid.UUID
	err = f.DB.Assignment.Query().Where(
		assignment.EpisodeIDIn(episodes...), assignment.DoctorIDEQ(acc.ID), assignment.EndedAtIsNil(),
	).Select(assignment.FieldEpisodeID).Scan(ctx, &ids)
	if err != nil {
		return false, nil, err
	}
	ofEpisode = make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		ofEpisode[id] = true
	}
	return false, ofEpisode, nil
}

// toOrderDTOs needs the episodes and patients loaded.
func (f *Feature) toOrderDTOs(ctx context.Context, acc *ent.Account, orders []*ent.TherapyOrder) ([]OrderDTO, error) {
	assignments := make([]*ent.Assignment, len(orders))
	var requested []uuid.UUID
	for i, order := range orders {
		a, err := f.assignmentOf(ctx, order)
		if err != nil {
			return nil, err
		}
		assignments[i] = a
		if hasOpenChangeRequest(order, a) {
			requested = append(requested, order.EpisodeID)
		}
	}
	seesAllRequests, mainDoctorOf, err := f.changeRequestVisibility(ctx, acc, requested)
	if err != nil {
		return nil, err
	}
	var accounts []int64
	for i, order := range orders {
		a := assignments[i]
		var therapistID, requestedBy *int64
		if a != nil {
			therapistID = a.TherapistID
			if hasOpenChangeRequest(order, a) && (seesAllRequests || mainDoctorOf[order.EpisodeID]) {
				requestedBy = a.ChangeRequestedBy
			}
		}
		accounts = append(accounts, care.Or0(therapistID), care.Or0(order.PreferredTherapistID), order.DoctorID, care.Or0(requestedBy))
	}
	people, err := care.LoadPeople(ctx, f.DB, accounts, nil)
	if err != nil {
		return nil, err
	}
	out := make([]OrderDTO, len(orders))
	for i, order := range orders {
		a := assignments[i]
		var therapistID *int64
		var assignedAt *time.Time
		var changeRequest *TherapistChangeRequestDTO
		if a != nil {
			therapistID, assignedAt = a.TherapistID, &a.StartedAt
			if hasOpenChangeRequest(order, a) && (seesAllRequests || mainDoctorOf[order.EpisodeID]) {
				changeRequest = &TherapistChangeRequestDTO{
					Reason:      *a.ChangeRequestReason,
					RequestedBy: people.Account(*a.ChangeRequestedBy),
					RequestedAt: *a.ChangeRequestedAt,
				}
			}
		}
		out[i] = OrderDTO{
			ID: order.ID, EpisodeID: order.EpisodeID, Patient: care.ToPatientRef(order.Edges.Episode.Edges.Patient),
			Kind: string(order.Kind), Skill: string(order.Skill), SessionCount: order.SessionCount, Status: string(order.Status),
			PreferredTherapist: people.Optional(order.PreferredTherapistID), Therapist: people.Optional(therapistID),
			Doctor: people.Account(order.DoctorID), CreatedAt: order.CreatedAt, AssignedAt: assignedAt, EndedAt: order.EndedAt,
			TherapistChangeRequest: changeRequest,
		}
	}
	return out, nil
}

func (f *Feature) assignmentOf(ctx context.Context, order *ent.TherapyOrder) (*ent.Assignment, error) {
	if order.Status == therapyorder.StatusAssigned {
		return care.OpenAssignment(ctx, f.DB, order)
	}
	last, err := f.DB.Assignment.Query().Where(assignment.OrderIDEQ(order.ID)).
		Order(ent.Desc(assignment.FieldStartedAt, assignment.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return last, err
}

type orderBody struct {
	Order OrderDTO `json:"order"`
}

func (f *Feature) showOrder(ctx context.Context, acc *ent.Account, id uuid.UUID) (*rest.Body[orderBody], error) {
	order, err := withOrderPatient(f.DB.TherapyOrder.Query().Where(therapyorder.IDEQ(id))).Only(ctx)
	if err != nil {
		return nil, err
	}
	dtos, err := f.toOrderDTOs(ctx, acc, []*ent.TherapyOrder{order})
	if err != nil {
		return nil, err
	}
	return rest.OK(orderBody{dtos[0]})
}

type OrderListInput struct {
	rest.Page
	Status    string `query:"status" enum:"waiting,assigned,completed,cancelled"`
	EpisodeID string `query:"episode_id" format:"uuid"`
}

type ordersBody struct {
	Orders     []OrderDTO `json:"orders" doc:"Newest first"`
	AssignedBy string     `json:"assigned_by" enum:"receptionist,main_doctor" doc:"Who assigns the therapists in this clinic"`
	NextCursor *string    `json:"next_cursor"`
}

// listOrders shows every order to whoever assigns staff; to a doctor or therapist, those of the patients they treat; to a
// therapist who only scores a patient, the assessment orders.
func (f *Feature) listOrders(ctx context.Context, acc *ent.Account, in *OrderListInput) (*rest.Body[ordersBody], error) {
	query := withOrderPatient(f.DB.TherapyOrder.Query()).Order(ent.Desc(therapyorder.FieldID)).Limit(in.Limit + 1)
	seesAll, err := f.Holds(ctx, acc, rbac.AppointmentsStaffAssign)
	if err != nil {
		return nil, err
	}
	if !seesAll {
		if err := f.RequirePermission(ctx, acc, rbac.RoadmapsView); err != nil {
			return nil, err
		}
		isTreating := therapyorder.HasEpisodeWith(treatmentepisode.Or(care.TreatsAsDoctor(acc.ID), care.TreatsAsTherapist(acc.ID)))
		isAssessing := therapyorder.And(
			therapyorder.KindEQ(therapyorder.KindAssessment), therapyorder.HasEpisodeWith(care.AssessesAsTherapist(acc.ID)),
		)
		query.Where(therapyorder.Or(isTreating, isAssessing))
	}
	query.Where(therapyorder.HasEpisodeWith(treatmentepisode.HasPatientWith(care.NotOwn(acc.ID))))
	if err := f.LogListView(ctx, acc, "therapy_orders"); err != nil {
		return nil, err
	}
	if in.Status != "" {
		query.Where(therapyorder.StatusEQ(therapyorder.Status(in.Status)))
	}
	if episodeID, err := uuid.Parse(in.EpisodeID); err == nil {
		query.Where(therapyorder.EpisodeIDEQ(episodeID))
	}
	if cursor, ok := in.After(); ok {
		query.Where(therapyorder.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(o *ent.TherapyOrder) uuid.UUID { return o.ID })
	dtos, err := f.toOrderDTOs(ctx, acc, rows)
	if err != nil {
		return nil, err
	}
	assignedBy, err := settings.Word(ctx, f.DB, "therapist_assigned_by")
	if err != nil {
		return nil, err
	}
	return rest.OK(ordersBody{dtos, assignedBy, next})
}

type OrderInput struct {
	rest.ID
	Body struct {
		ClientKey            uuid.UUID `json:"client_key"`
		Kind                 string    `json:"kind" enum:"therapy,assessment"`
		Skill                string    `json:"skill" enum:"physical,occupational,speech"`
		SessionCount         *int      `json:"session_count,omitempty" minimum:"1"`
		PreferredTherapistID *int64    `json:"preferred_therapist_id,omitempty"`
	}
}

var orderer = care.Party{Relation: care.MainDoctor, Permission: rbac.TherapyOrdersManage}

func (f *Feature) createOrder(ctx context.Context, acc *ent.Account, in *OrderInput) (*rest.Body[orderBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "treatment_episode", in.ID.ID, orderer)
	if err != nil {
		return nil, err
	}
	if preferred := in.Body.PreferredTherapistID; preferred != nil {
		isTherapist, err := f.DB.TherapistSkill.Query().Where(therapistskill.TherapistIDEQ(*preferred),
			therapistskill.SkillEQ(therapistskill.Skill(in.Body.Skill)),
			therapistskill.HasTherapistWith(care.WorksHere())).Exist(ctx)
		if err != nil {
			return nil, err
		}
		if !isTherapist || *preferred == care.Or0(cs.Patient.AccountID) {
			return nil, rest.Invalid("preferred_therapist_id", "Hãy chọn kỹ thuật viên của phòng khám có chuyên môn này.")
		}
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "therapy_order.create", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeOrder(ctx, db, actor, cs, in)
	})
	if err != nil {
		return nil, err
	}
	return f.showOrder(ctx, acc, id)
}

func (f *Feature) storeOrder(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *OrderInput) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := cs.RequireActive(); err != nil {
		return uuid.Nil, err
	}
	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if examination == nil {
		return uuid.Nil, rest.Refuse("missing_data", "Người bệnh chưa có chẩn đoán.")
	}
	roadmap, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	create := db.TherapyOrder.Create().SetEpisodeID(cs.Episode.ID).SetDoctorID(actor.Account.ID).
		SetKind(therapyorder.Kind(in.Body.Kind)).SetSkill(therapyorder.Skill(in.Body.Skill)).
		SetNillableSessionCount(in.Body.SessionCount).SetNillablePreferredTherapistID(in.Body.PreferredTherapistID).
		SetCreatedAt(f.Now())
	if roadmap != nil {
		create.SetRoadmapVersionID(roadmap.ID)
	} else if in.Body.Kind == "therapy" {
		return uuid.Nil, rest.Refuse("roadmap_not_approved", "Hãy duyệt lộ trình trước.")
	}
	order, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	kind := map[string]any{"kind": order.Kind}
	if err := f.LogWith(ctx, db, actor, cs, "therapy_order.created", "therapy_order", order.ID, kind); err != nil {
		return uuid.Nil, err
	}
	candidates, err := f.candidatesFor(ctx, db, order, cs.Patient)
	if err != nil {
		return uuid.Nil, err
	}
	if len(candidates) == 0 {
		err = f.tellNobodyIsFree(ctx, db, order.EpisodeID)
	}
	return order.ID, err
}

func (f *Feature) tellNobodyIsFree(ctx context.Context, db *ent.Client, episodeID uuid.UUID) error {
	doctor, err := care.MainDoctorID(ctx, db, episodeID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "therapy_order.waiting", Title: "Chưa có KTV phù hợp",
		Body: "Một chỉ định đang chờ KTV. Mở ứng dụng để chỉnh chỉ định hoặc thời gian.",
	}, doctor)
}

// openOrder checks that the account is one of the parties of the order's patient.
func (f *Feature) openOrder(
	ctx context.Context, acc *ent.Account, id uuid.UUID, allowed ...care.Party,
) (care.Actor, *care.Case, *ent.TherapyOrder, error) {
	order, err := f.DB.TherapyOrder.Get(ctx, id)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	cs, err := f.Case(ctx, f.DB, order.EpisodeID)
	if err != nil {
		return care.Actor{}, nil, nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "therapy_order", id, allowed...)
	return actor, cs, order, err
}

// cancelOrder ends the therapist's part and frees the booked slots. What was done stays.
func (f *Feature) cancelOrder(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	actor, cs, _, err := f.openOrder(ctx, acc, in.ID, orderer)
	if err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		order, err := db.TherapyOrder.Get(ctx, in.ID)
		if err != nil || order.Status == therapyorder.StatusCancelled {
			return err
		}
		if order.Status == therapyorder.StatusCompleted {
			return rest.Refuse("wrong_state", "Chỉ định này đã hoàn tất.")
		}
		if err := order.Update().SetStatus(therapyorder.StatusCancelled).SetEndedAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "therapy_order.cancelled", "therapy_order", order.ID); err != nil {
			return err
		}
		if err := f.Bookings.StopSessions(ctx, db, actor, cs, order.ID); err != nil || order.Status != therapyorder.StatusAssigned {
			return err
		}
		_, err = f.endUnlessStillNeeded(ctx, db, actor, cs, order, "Bác sĩ hủy chỉ định")
		return err
	})
}

// RemindWaiting tells the main doctor once about each order that has waited for a therapist longer than the clinic
// allows.
func (f *Feature) RemindWaiting(ctx context.Context) error {
	days, isSet, err := settings.NumberIfSet(ctx, f.DB, "waitlist_days")
	if err != nil || !isSet {
		return err
	}
	waiting, err := f.DB.TherapyOrder.Query().Where(
		therapyorder.StatusEQ(therapyorder.StatusWaiting), therapyorder.WaitingRemindedAtIsNil(),
		therapyorder.CreatedAtLT(care.StartOf(f.Today().AddDate(0, 0, -days))),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, order := range waiting {
		dueOn, err := f.AfterDays(ctx, f.DB, care.ClinicDeadline, care.DateOf(order.CreatedAt), days)
		if err != nil {
			return err
		}
		if !f.IsOverdue(dueOn) {
			continue
		}
		err = f.InTx(ctx, func(db *ent.Client) error {
			// Skip one that got a therapist, or that another server reminded of, in the meantime.
			waiting, err := db.TherapyOrder.Update().Where(
				therapyorder.IDEQ(order.ID), therapyorder.StatusEQ(therapyorder.StatusWaiting), therapyorder.WaitingRemindedAtIsNil(),
			).SetWaitingRemindedAt(f.Now()).Save(ctx)
			if err != nil || waiting == 0 {
				return err
			}
			return f.tellNobodyIsFree(ctx, db, order.EpisodeID)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
