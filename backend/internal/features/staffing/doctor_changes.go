package staffing

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/doctorchange"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ChangeDTO struct {
	ID             uuid.UUID        `json:"id"`
	Patient        care.PatientRef  `json:"patient"`
	EpisodeID      uuid.UUID        `json:"episode_id"`
	From           care.AccountRef  `json:"from"`
	To             care.AccountRef  `json:"to"`
	Reason         string           `json:"reason"`
	Status         string           `json:"status" enum:"pending,approved,rejected"`
	RequestedBy    care.AccountRef  `json:"requested_by"`
	CreatedAt      time.Time        `json:"created_at"`
	HasHandover    bool             `json:"has_handover"`
	DecidedBy      *care.AccountRef `json:"decided_by"`
	DecisionReason *string          `json:"decision_reason"`
}

func (f *Feature) toChangeDTOs(ctx context.Context, rows []*ent.DoctorChange) ([]ChangeDTO, error) {
	var accounts []int64
	for _, row := range rows {
		accounts = append(accounts, row.FromAccountID, row.ToAccountID, row.RequestedBy, care.Or0(row.DecidedBy))
	}
	people, err := care.LoadPeople(ctx, f.DB, accounts, nil)
	out := make([]ChangeDTO, len(rows))
	for i, row := range rows {
		out[i] = ChangeDTO{
			ID: row.ID, Patient: care.ToPatientRef(row.Edges.Episode.Edges.Patient), EpisodeID: row.EpisodeID,
			From: people.Account(row.FromAccountID), To: people.Account(row.ToAccountID), Reason: row.Reason, Status: string(row.Status),
			RequestedBy: people.Account(row.RequestedBy), CreatedAt: row.CreatedAt, HasHandover: row.HandoverNote != nil,
			DecidedBy: people.Optional(row.DecidedBy), DecisionReason: row.DecisionReason,
		}
	}
	return out, err
}

func withChangePatient(q *ent.DoctorChangeQuery) *ent.DoctorChangeQuery {
	return q.WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() })
}

type changeBody struct {
	Request ChangeDTO `json:"request"`
}

func (f *Feature) showChange(ctx context.Context, id uuid.UUID) (*rest.Body[changeBody], error) {
	row, err := withChangePatient(f.DB.DoctorChange.Query().Where(doctorchange.IDEQ(id))).Only(ctx)
	if err != nil {
		return nil, err
	}
	return f.changeAnswer(ctx, row)
}

func (f *Feature) changeAnswer(ctx context.Context, row *ent.DoctorChange) (*rest.Body[changeBody], error) {
	dtos, err := f.toChangeDTOs(ctx, []*ent.DoctorChange{row})
	if err != nil {
		return nil, err
	}
	return rest.OK(changeBody{dtos[0]})
}

type ChangeListInput struct {
	rest.Page
	Status string `query:"status" enum:"pending,approved,rejected"`
}

type changesBody struct {
	Requests   []ChangeDTO `json:"requests" doc:"Newest first"`
	NextCursor *string     `json:"next_cursor"`
}

// listChanges shows every request to whoever asks for or decides them; to a main doctor, those about their patients.
func (f *Feature) listChanges(ctx context.Context, acc *ent.Account, in *ChangeListInput) (*rest.Body[changesBody], error) {
	query := withChangePatient(f.DB.DoctorChange.Query()).Order(ent.Desc(doctorchange.FieldID)).Limit(in.Limit + 1)
	seesAll, err := f.Holds(ctx, acc, rbac.AppointmentsStaffAssign, rbac.DoctorChangesDecide)
	if err != nil {
		return nil, err
	}
	if !seesAll {
		if err := f.RequirePermission(ctx, acc, rbac.RoadmapsView); err != nil {
			return nil, err
		}
		query.Where(doctorchange.HasEpisodeWith(care.TreatsAsDoctor(acc.ID)))
	}
	query.Where(doctorchange.HasEpisodeWith(treatmentepisode.HasPatientWith(care.NotOwn(acc.ID))))
	if err := f.LogListView(ctx, acc, "doctor_changes"); err != nil {
		return nil, err
	}
	if in.Status != "" {
		query.Where(doctorchange.StatusEQ(doctorchange.Status(in.Status)))
	}
	if cursor, ok := in.After(); ok {
		query.Where(doctorchange.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(it *ent.DoctorChange) uuid.UUID { return it.ID })
	dtos, err := f.toChangeDTOs(ctx, rows)
	if err != nil {
		return nil, err
	}
	return rest.OK(changesBody{dtos, next})
}

type ChangeRequestInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		DoctorID  int64     `json:"doctor_id"`
		Reason    string    `json:"reason" minLength:"1" pattern:"\\S"`
	}
}

func (f *Feature) requestChange(ctx context.Context, acc *ent.Account, in *ChangeRequestInput) (*rest.Body[changeBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "treatment_episode", in.ID.ID,
		care.Party{Relation: care.Staff, Permission: rbac.AppointmentsStaffAssign})
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "doctor_change.request", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		if err := cs.RequireOpen(); err != nil {
			return uuid.Nil, err
		}
		current, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
		if err != nil {
			return uuid.Nil, err
		}
		if current == 0 {
			return uuid.Nil, rest.Refuse("wrong_state", "Đợt điều trị này chưa có bác sĩ chính để thay.")
		}
		isPending, err := db.DoctorChange.Query().
			Where(doctorchange.EpisodeIDEQ(cs.Episode.ID), doctorchange.StatusEQ(doctorchange.StatusPending)).Exist(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if isPending {
			return uuid.Nil, rest.Refuse("wrong_state", "Đợt điều trị này đang có một yêu cầu khác chờ xử lý.")
		}
		if in.Body.DoctorID == current || in.Body.DoctorID == care.Or0(cs.Patient.AccountID) {
			return uuid.Nil, rest.Invalid("doctor_id", "Hãy chọn một bác sĩ khác.")
		}
		if err := care.RequireRoom(ctx, db, in.Body.DoctorID); err != nil {
			return uuid.Nil, err
		}
		request, err := db.DoctorChange.Create().SetEpisodeID(cs.Episode.ID).SetFromAccountID(current).SetToAccountID(in.Body.DoctorID).
			SetReason(in.Body.Reason).SetRequestedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, cs, "doctor_change.requested", "doctor_change", request.ID); err != nil {
			return uuid.Nil, err
		}
		return request.ID, f.tellDeciders(ctx, db, cs, request)
	})
	if err != nil {
		return nil, err
	}
	return f.showChange(ctx, id)
}

func isInvolved(accountID int64, cs *care.Case, request *ent.DoctorChange) bool {
	return slices.Contains([]int64{request.FromAccountID, request.ToAccountID, request.RequestedBy, care.Or0(cs.Patient.AccountID)}, accountID)
}

// deciders are those who decide this request: whoever may and isn't involved in it, or everybody who may when all are.
func (f *Feature) deciders(ctx context.Context, db *ent.Client, cs *care.Case, request *ent.DoctorChange) ([]int64, error) {
	holders, err := f.HolderIDs(ctx, db, rbac.DoctorChangesDecide)
	impartial := slices.DeleteFunc(slices.Clone(holders), func(id int64) bool { return isInvolved(id, cs, request) })
	if len(impartial) == 0 {
		return holders, err
	}
	return impartial, err
}

func (f *Feature) tellDeciders(ctx context.Context, db *ent.Client, cs *care.Case, request *ent.DoctorChange) error {
	err := f.Tell(ctx, db, care.Notice{
		Type: "doctor_change.handover_needed", Title: "Cần viết bàn giao",
		Body: "Có yêu cầu đổi bác sĩ cho một người bệnh của bạn. Mở ứng dụng để viết bàn giao.",
	}, request.FromAccountID)
	if err != nil {
		return err
	}
	news := care.Notice{
		Type: "doctor_change.requested", Title: "Yêu cầu đổi bác sĩ chính",
		Body: "Có yêu cầu đổi bác sĩ chính chờ duyệt. Mở ứng dụng để xem.",
	}
	deciders, err := f.deciders(ctx, db, cs, request)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, news, deciders...)
}

func (f *Feature) loadChange(ctx context.Context, id uuid.UUID) (*ent.DoctorChange, *care.Case, error) {
	request, err := withChangePatient(f.DB.DoctorChange.Query().Where(doctorchange.IDEQ(id))).Only(ctx)
	if err != nil {
		return nil, nil, err
	}
	episode := request.Edges.Episode
	return request, &care.Case{Episode: episode, Patient: episode.Edges.Patient}, nil
}

var changeDecider = care.Party{Relation: care.Staff, Permission: rbac.DoctorChangesDecide}

type changeDetailBody struct {
	Request      ChangeDTO `json:"request"`
	HandoverNote *string   `json:"handover_note"`
	HasFromLeft  bool      `json:"has_from_left" doc:"The old main doctor left, so whoever decides writes the handover"`
}

func (f *Feature) getChange(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[changeDetailBody], error) {
	request, cs, err := f.loadChange(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "doctor_change", in.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView}, changeDecider)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "doctor_change", in.ID); err != nil {
		return nil, err
	}
	shown, err := f.changeAnswer(ctx, request)
	if err != nil {
		return nil, err
	}
	isThere, err := care.StillWorks(ctx, f.DB, request.FromAccountID)
	if err != nil {
		return nil, err
	}
	return rest.OK(changeDetailBody{shown.Body.Request, request.HandoverNote, !isThere})
}

// writeDoctorHandover: the old main doctor writes it. Whoever decides writes it only when that doctor has left.
func (f *Feature) writeDoctorHandover(ctx context.Context, acc *ent.Account, in *HandoverInput) (*rest.Body[changeBody], error) {
	id := in.ID.ID
	request, cs, err := f.loadChange(ctx, id)
	if err != nil {
		return nil, err
	}
	writer := care.Party{Relation: care.MainDoctor, Permission: rbac.HandoversWrite}
	if isThere, err := care.StillWorks(ctx, f.DB, request.FromAccountID); err != nil {
		return nil, err
	} else if !isThere {
		writer = changeDecider
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "doctor_change", id, writer)
	if err != nil {
		return nil, err
	}
	return f.changeRequest(ctx, cs, id, func(db *ent.Client, request *ent.DoctorChange) error {
		if request.HandoverNote != nil && *request.HandoverNote == in.Body.HandoverNote {
			return nil
		}
		if err := requirePending(request); err != nil {
			return err
		}
		if err := request.Update().SetHandoverNote(in.Body.HandoverNote).SetHandoverBy(acc.ID).Exec(ctx); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "doctor_change.handover_written", "doctor_change", id)
	})
}

// changeRequest runs change on the request while nobody else can change its episode.
func (f *Feature) changeRequest(
	ctx context.Context, cs *care.Case, id uuid.UUID, change func(db *ent.Client, request *ent.DoctorChange) error,
) (*rest.Body[changeBody], error) {
	err := f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		request, err := db.DoctorChange.Get(ctx, id)
		if err != nil {
			return err
		}
		return change(db, request)
	})
	if err != nil {
		return nil, err
	}
	return f.showChange(ctx, id)
}

func requirePending(request *ent.DoctorChange) error {
	if request.Status == doctorchange.StatusPending {
		return nil
	}
	return rest.Refuse("wrong_state", "Yêu cầu này đã được quyết định rồi.")
}

type ChangeDecisionInput struct {
	rest.ID
	Body struct {
		Approved bool   `json:"approved"`
		Reason   string `json:"reason,omitempty" doc:"Required to reject, and to decide a request you are involved in"`
	}
}

// decideChange leaves the decision to somebody who isn't involved. When nobody else may decide, the one involved does,
// says why, and that is logged.
func (f *Feature) decideChange(ctx context.Context, acc *ent.Account, in *ChangeDecisionInput) (*rest.Body[changeBody], error) {
	id := in.ID.ID
	request, cs, err := f.loadChange(ctx, id)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "doctor_change", id, changeDecider)
	if err != nil {
		return nil, err
	}
	isSelfApproval := isInvolved(acc.ID, cs, request)
	if isSelfApproval {
		deciders, err := f.deciders(ctx, f.DB, cs, request)
		if err != nil {
			return nil, err
		}
		// A super admin may decide without being one of the holders.
		if slices.ContainsFunc(deciders, func(id int64) bool { return !isInvolved(id, cs, request) }) {
			return nil, f.Refuse(ctx, acc, cs.Patient, "doctor_change", id)
		}
	}
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" && (!in.Body.Approved || isSelfApproval) {
		return nil, rest.Invalid("reason", "Hãy ghi rõ lý do.")
	}
	wanted := doctorchange.StatusApproved
	if !in.Body.Approved {
		wanted = doctorchange.StatusRejected
	}
	return f.changeRequest(ctx, cs, id, func(db *ent.Client, request *ent.DoctorChange) error {
		if request.Status == wanted {
			return nil
		}
		if err := requirePending(request); err != nil {
			return err
		}
		update := request.Update().SetStatus(wanted).SetDecidedBy(acc.ID).SetDecidedAt(f.Now())
		if reason != "" {
			update.SetDecisionReason(reason)
		}
		if isSelfApproval {
			if err := f.Log(ctx, db, actor, cs, "doctor_change.decided_by_involved", "doctor_change", id); err != nil {
				return err
			}
		}
		if in.Body.Approved {
			if err := f.replaceDoctor(ctx, db, actor, cs, request); err != nil {
				return err
			}
			if err := update.Exec(ctx); err != nil {
				return err
			}
			return f.tellDoctorChanged(ctx, db, cs, request)
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "doctor_change.rejected", "doctor_change", id); err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "doctor_change.rejected", Title: "Không đổi bác sĩ chính",
			Body: "Yêu cầu đổi bác sĩ bị từ chối. Mở ứng dụng để xem lý do.",
		}, request.RequestedBy)
	})
}

// replaceDoctor ends one assignment and begins the other at the same moment. Pending proposals and planned visits move
// along; the reception finds each booked visit a time with the new doctor.
func (f *Feature) replaceDoctor(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, request *ent.DoctorChange) error {
	if err := cs.RequireOpen(); err != nil {
		return err
	}
	if request.HandoverNote == nil {
		return errNoHandover()
	}
	old, err := db.Assignment.Query().Where(
		assignment.EpisodeIDEQ(cs.Episode.ID), assignment.DoctorIDEQ(request.FromAccountID), assignment.EndedAtIsNil(),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return rest.Refuse("wrong_state", "Bác sĩ chính đã được thay đổi rồi.")
	}
	if err != nil {
		return err
	}
	// The new doctor goes on with the treatment that the old one wanted to stop.
	err = db.EpisodeClosure.Update().Where(episodeclosure.EpisodeIDEQ(cs.Episode.ID), isOpenClosure,
		episodeclosure.ReasonEQ(episodeclosure.ReasonDoctorStopped)).SetStatus(episodeclosure.StatusWithdrawn).Exec(ctx)
	if err != nil {
		return err
	}
	if err := care.RequireRoom(ctx, db, request.ToAccountID); err != nil {
		return err
	}
	if err := old.Update().SetHandoverNote(*request.HandoverNote).SetApprovedBy(actor.Account.ID).Exec(ctx); err != nil {
		return err
	}
	now := f.Now()
	if err := f.endAssignment(ctx, db, actor, cs, old, now, request.Reason); err != nil {
		return err
	}
	created, err := db.Assignment.Create().SetEpisodeID(cs.Episode.ID).SetDoctorID(request.ToAccountID).SetStartedAt(now).
		SetCreatedBy(request.RequestedBy).SetApprovedBy(actor.Account.ID).Save(ctx)
	if err != nil {
		return err
	}
	if err := f.Log(ctx, db, actor, cs, "assignment.started", "assignment", created.ID); err != nil {
		return err
	}

	err = db.Proposal.Update().Where(proposal.EpisodeIDEQ(cs.Episode.ID), proposal.StatusEQ(proposal.StatusPending)).
		SetDoctorID(request.ToAccountID).Exec(ctx)
	if err != nil {
		return err
	}
	ofEpisode := visit.EpisodeIDEQ(cs.Episode.ID)
	err = db.Visit.Update().Where(ofEpisode, visit.StatusEQ(visit.StatusPlanned)).SetDoctorID(request.ToAccountID).Exec(ctx)
	if err != nil {
		return err
	}
	booked, err := db.Visit.Query().Where(
		ofEpisode, visit.StatusEQ(visit.StatusBooked), visit.StartsAtGT(f.Now()), visit.DoctorIDEQ(request.FromAccountID),
	).IDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range booked {
		if err := f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindRebook, care.About{VisitID: id}); err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) tellDoctorChanged(ctx context.Context, db *ent.Client, cs *care.Case, request *ent.DoctorChange) error {
	news := care.Notice{Type: "doctor_change.approved", Title: "Đã đổi bác sĩ chính", Body: "Bác sĩ chính đã đổi. Mở ứng dụng để xem."}
	staff, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if err := f.Tell(ctx, db, news, append(staff, request.RequestedBy, request.FromAccountID, request.ToAccountID)...); err != nil {
		return err
	}
	return f.TellOrCall(ctx, db, cs.Patient, news, false, calltask.KindTellChange, care.About{EpisodeID: cs.Episode.ID})
}
