package staffing

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/alert"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/doctorchange"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

var (
	closer        = care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsApprove}
	closureJudge  = care.Party{Relation: care.Staff, Permission: rbac.ClosuresDecide}
	isOpenClosure = episodeclosure.StatusIn(episodeclosure.StatusPending, episodeclosure.StatusApproved)
)

type ClosureInput struct {
	rest.ID
	Body struct {
		Reason             string `json:"reason" enum:"completed,transferred,patient_stopped,lost_contact,doctor_stopped,out_of_scope,condition_changed,deceased"`
		Summary            string `json:"summary" minLength:"1" pattern:"\\S" doc:"What was reached, why it ends, and where the patient goes next"`
		IsCommitmentSigned bool   `json:"is_commitment_signed,omitempty" doc:"patient_stopped: they signed on paper that they stop against advice"`
	}
}

type ClosureDTO struct {
	ID                 uuid.UUID        `json:"id"`
	EpisodeID          uuid.UUID        `json:"episode_id"`
	Patient            care.PatientRef  `json:"patient"`
	Reason             string           `json:"reason" enum:"completed,transferred,patient_stopped,lost_contact,doctor_stopped,out_of_scope,condition_changed,deceased"`
	Status             string           `json:"status" enum:"pending,approved,closed,withdrawn,rejected" doc:"approved: the doctor may stop once due_on has come"`
	Summary            string           `json:"summary"`
	IsCommitmentSigned bool             `json:"is_commitment_signed"`
	DueOn              *string          `json:"due_on" format:"date" doc:"The first day it may end"`
	IsDue              bool             `json:"is_due" doc:"Whether somebody can act on it now"`
	RequestedBy        care.AccountRef  `json:"requested_by"`
	RequestedAt        time.Time        `json:"requested_at"`
	DecidedBy          *care.AccountRef `json:"decided_by"`
	DecisionNote       *string          `json:"decision_note"`
	ClosedAt           *time.Time       `json:"closed_at"`
}

type closureBody struct {
	Closure *ClosureDTO `json:"closure" doc:"The last attempt to end this treatment, or null"`
}

type closuresBody struct {
	Closures []ClosureDTO `json:"closures" doc:"Those somebody has to decide now, oldest first"`
}

// toClosureDTO needs the episode with its patient, the requester and the decider loaded.
func (f *Feature) toClosureDTO(c *ent.EpisodeClosure) ClosureDTO {
	dto := ClosureDTO{
		ID: c.ID, EpisodeID: c.EpisodeID, Patient: care.ToPatientRef(c.Edges.Episode.Edges.Patient), Reason: string(c.Reason),
		Status: string(c.Status), Summary: c.Summary, IsCommitmentSigned: c.IsCommitmentSigned, DueOn: care.Day(c.DueOn),
		IsDue: f.isDue(c), RequestedBy: care.ToAccountRef(c.Edges.Requester), RequestedAt: c.CreatedAt, DecisionNote: c.DecisionNote,
	}
	if c.Edges.Decider != nil {
		by := care.ToAccountRef(c.Edges.Decider)
		dto.DecidedBy = &by
	}
	if c.Status == episodeclosure.StatusClosed {
		dto.ClosedAt = c.Edges.Episode.ClosedAt
	}
	return dto
}

func withPeople(q *ent.EpisodeClosureQuery) *ent.EpisodeClosureQuery {
	return q.WithRequester().WithDecider().WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() })
}

func (f *Feature) isDue(c *ent.EpisodeClosure) bool {
	return c.DecidedAt == nil && c.DueOn == nil && c.Status == episodeclosure.StatusPending ||
		c.DueOn != nil && !f.Today().Before(*c.DueOn) &&
			(c.Status == episodeclosure.StatusPending || c.Status == episodeclosure.StatusApproved)
}

func openClosure(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*ent.EpisodeClosure, error) {
	open, err := db.EpisodeClosure.Query().Where(episodeclosure.EpisodeIDEQ(episodeID), isOpenClosure).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return open, err
}

// closeEpisode ends the treatment, or asks to. Whoever ends it early needs a second side: the patient's signature, or a
// notice and somebody's approval.
func (f *Feature) closeEpisode(ctx context.Context, acc *ent.Account, in *ClosureInput) (*rest.Body[closureBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closer)
	if err != nil {
		return nil, err
	}
	reason, summary := episodeclosure.Reason(in.Body.Reason), strings.TrimSpace(in.Body.Summary)
	isSigned := reason == episodeclosure.ReasonPatientStopped && in.Body.IsCommitmentSigned
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		// A hospital stay may end the treatment, so this isn't RequireActive.
		if cs.Episode.Status != treatmentepisode.StatusAdmitted {
			// Sent twice: the first one counts.
			isSame, err := db.EpisodeClosure.Query().Where(episodeclosure.EpisodeIDEQ(cs.Episode.ID),
				episodeclosure.StatusEQ(episodeclosure.StatusClosed), episodeclosure.ReasonEQ(reason),
				episodeclosure.RequestedByEQ(acc.ID)).Exist(ctx)
			if err != nil || isSame {
				return err
			}
			return rest.Refuse("wrong_state", "Đợt điều trị này đã kết thúc.")
		}
		open, err := openClosure(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		if open != nil && open.Reason == reason && !isSigned {
			if open.Status == episodeclosure.StatusPending {
				return nil
			}
			if !f.isDue(open) {
				return rest.Refuse("closing", "Thời hạn thông báo vẫn đang chạy.")
			}
			if err := f.settleAlert(ctx, db, actor, cs, reason); err != nil {
				return err
			}
			if open, err = open.Update().SetSummary(summary).Save(ctx); err != nil {
				return err
			}
			return f.end(ctx, db, actor, cs, open)
		}
		if err := f.settleAlert(ctx, db, actor, cs, reason); err != nil {
			return err
		}
		if open != nil {
			if err := open.Update().SetStatus(episodeclosure.StatusWithdrawn).Exec(ctx); err != nil {
				return err
			}
		}
		create := db.EpisodeClosure.Create().SetEpisodeID(cs.Episode.ID).SetReason(reason).SetSummary(summary).
			SetIsCommitmentSigned(isSigned).SetRequestedBy(acc.ID).SetCreatedAt(f.Now())
		if !needsApproval(reason) || isSigned {
			stored, err := create.Save(ctx)
			if err != nil {
				return err
			}
			return f.end(ctx, db, actor, cs, stored)
		}
		return f.ask(ctx, db, actor, cs, create, reason)
	})
	if err != nil {
		return nil, err
	}
	return f.lastClosure(ctx, cs.Episode.ID)
}

func needsApproval(reason episodeclosure.Reason) bool {
	return reason == episodeclosure.ReasonLostContact || reason == episodeclosure.ReasonPatientStopped ||
		reason == episodeclosure.ReasonDoctorStopped
}

// settleAlert refuses while the patient feels unwell. Somebody who died, or whom another hospital took over, leaves
// nothing to look at.
func (f *Feature) settleAlert(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, reason episodeclosure.Reason) error {
	open, err := db.Alert.Query().Where(alert.EpisodeIDEQ(cs.Episode.ID), alert.ClosedAtIsNil()).Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	outcome := map[episodeclosure.Reason]string{
		episodeclosure.ReasonDeceased: "Người bệnh đã mất", episodeclosure.ReasonTransferred: "Nơi khác đã nhận người bệnh",
	}[reason]
	if outcome == "" {
		return rest.Refuse("alert_open", "Người bệnh có báo thấy không ổn. Hãy đóng cảnh báo đó trước.")
	}
	if err := open.Update().SetOutcome(outcome).SetClosedBy(actor.Account.ID).SetClosedAt(f.Now()).Exec(ctx); err != nil {
		return err
	}
	return f.Log(ctx, db, actor, cs, "alert.closed", "alert", open.ID)
}

// ask begins the wait. A doctor who stops needs the approval before the notice, the others need the notice first.
func (f *Feature) ask(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, create *ent.EpisodeClosureCreate, reason episodeclosure.Reason,
) error {
	if reason == episodeclosure.ReasonLostContact {
		if err := f.Bookings.RequirePhoned(ctx, db, cs.Patient.ID); err != nil {
			return err
		}
	}
	if reason != episodeclosure.ReasonDoctorStopped {
		notice := "close_notice_days"
		if reason == episodeclosure.ReasonPatientStopped {
			notice = "stop_commitment_days"
		}
		days, err := settings.Number(ctx, db, notice)
		if err != nil {
			return err
		}
		create.SetDueOn(f.Today().AddDate(0, 0, days))
		// Others can use the slots meanwhile.
		if err := f.Bookings.StopTreatment(ctx, db, actor, cs); err != nil {
			return err
		}
	}
	stored, err := create.Save(ctx)
	if err != nil {
		return err
	}
	if err := f.Log(ctx, db, actor, cs, "episode.closing", "episode_closure", stored.ID); err != nil {
		return err
	}
	if reason == episodeclosure.ReasonDoctorStopped {
		return f.tellJudges(ctx, db)
	}
	return f.tellPatientItEnds(ctx, db, cs, "Đợt điều trị sắp kết thúc",
		"Các lịch hẹn còn lại đã hủy. Muốn tập tiếp, hãy liên hệ phòng khám trước "+stored.DueOn.Format("02/01/2006")+
			". Có dấu hiệu đột quỵ thì gọi 113.")
}

func (f *Feature) tellJudges(ctx context.Context, db *ent.Client) error {
	return f.TellHolders(ctx, db, care.Notice{
		Type: "episode.closing", Title: "Đóng đợt điều trị chờ duyệt", Body: "Có một đợt điều trị chờ bạn duyệt đóng. Mở ứng dụng để xem.",
	}, rbac.ClosuresDecide)
}

func (f *Feature) tellPatientItEnds(ctx context.Context, db *ent.Client, cs *care.Case, title, body string) error {
	return f.TellOrCall(ctx, db, cs.Patient, care.Notice{Type: "episode.closing", Title: title, Body: body},
		false, calltask.KindTellChange, care.About{EpisodeID: cs.Episode.ID})
}

// end closes the episode: every slot becomes free, nothing waits any more, and those who treated the patient lose
// access in the same transaction.
func (f *Feature) end(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, c *ent.EpisodeClosure) error {
	if err := f.Bookings.StopTreatment(ctx, db, actor, cs); err != nil {
		return err
	}
	doctorID, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if err := f.endWork(ctx, db, actor, cs, c.Reason); err != nil {
		return err
	}
	if err := c.Update().SetStatus(episodeclosure.StatusClosed).Exec(ctx); err != nil {
		return err
	}
	err = db.TreatmentEpisode.UpdateOneID(cs.Episode.ID).SetStatus(treatmentepisode.StatusDischarged).SetClosedAt(f.Now()).
		ClearHospitalizedAt().Exec(ctx)
	if err != nil {
		return err
	}
	if err := f.Log(ctx, db, actor, cs, "episode.closed", "episode", cs.Episode.ID); err != nil {
		return err
	}
	switch c.Reason {
	case episodeclosure.ReasonDeceased:
		// Nobody phones a family about the end of the treatment of somebody who died.
		return f.TellHolders(ctx, db, care.Notice{
			Type: "episode.closed", Title: "Một người bệnh đã mất", Body: "Đợt điều trị đã đóng. Mở ứng dụng để xem.",
		}, rbac.ClosuresDecide)
	case episodeclosure.ReasonConditionChanged:
		return f.startAgain(ctx, db, actor, cs, doctorID)
	}
	return f.TellOrCall(ctx, db, cs.Patient, care.Notice{
		Type: "episode.closed", Title: "Đợt điều trị đã kết thúc", Body: "Các lịch hẹn còn lại đã hủy. Mở ứng dụng để xem.",
	}, false, calltask.KindTellChange, care.About{EpisodeID: cs.Episode.ID})
}

// startAgain opens the next episode with the same doctor, so the patient is never without one.
func (f *Feature) startAgain(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, doctorID int64) error {
	next, err := db.TreatmentEpisode.Create().SetPatientID(cs.Patient.ID).SetConditionCode(cs.Episode.ConditionCode).
		SetAdmittedAt(f.Now()).Save(ctx)
	if err != nil {
		return err
	}
	err = db.Assignment.Create().SetEpisodeID(next.ID).SetDoctorID(doctorID).SetStartedAt(f.Now()).
		SetCreatedBy(actor.Account.ID).Exec(ctx)
	if err != nil {
		return err
	}
	return f.Log(ctx, db, actor, &care.Case{Patient: cs.Patient, Episode: next}, "episode.opened", "episode", next.ID)
}

// endWork closes what still waits for somebody, then every assignment.
func (f *Feature) endWork(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, reason episodeclosure.Reason) error {
	const note = "Đợt điều trị đã kết thúc"
	id, now := cs.Episode.ID, f.Now()
	ended := therapyorder.StatusCancelled
	if reason == episodeclosure.ReasonCompleted {
		ended = therapyorder.StatusCompleted
	}
	if err := db.TherapyOrder.Update().Where(therapyorder.EpisodeIDEQ(id), therapyorder.StatusEQ(therapyorder.StatusAssigned)).
		SetStatus(ended).SetEndedAt(now).Exec(ctx); err != nil {
		return err
	}
	if err := db.TherapyOrder.Update().Where(therapyorder.EpisodeIDEQ(id), therapyorder.StatusEQ(therapyorder.StatusWaiting)).
		SetStatus(therapyorder.StatusCancelled).SetEndedAt(now).Exec(ctx); err != nil {
		return err
	}
	if err := db.RoadmapVersion.Update().Where(roadmapversion.EpisodeIDEQ(id), roadmapversion.StatusEQ(roadmapversion.StatusDraft)).
		SetStatus(roadmapversion.StatusOutdated).Exec(ctx); err != nil {
		return err
	}
	if err := db.Proposal.Update().Where(proposal.EpisodeIDEQ(id), proposal.StatusEQ(proposal.StatusPending)).
		SetStatus(proposal.StatusRejected).SetDecisionReason(note).SetDecidedAt(now).Exec(ctx); err != nil {
		return err
	}
	if err := db.DoctorChange.Update().Where(doctorchange.EpisodeIDEQ(id), doctorchange.StatusEQ(doctorchange.StatusPending)).
		SetStatus(doctorchange.StatusRejected).SetDecisionReason(note).SetDecidedAt(now).SetDecidedBy(actor.Account.ID).
		Exec(ctx); err != nil {
		return err
	}
	open, err := db.Assignment.Query().Where(assignment.EpisodeIDEQ(id), assignment.EndedAtIsNil()).All(ctx)
	if err != nil {
		return err
	}
	var therapists []int64
	for _, a := range open {
		if err := f.endAssignment(ctx, db, actor, cs, a, now, note); err != nil {
			return err
		}
		therapists = append(therapists, care.Or0(a.TherapistID))
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "episode.closed", Title: note, Body: "Một người bệnh của bạn đã kết thúc điều trị. Các buổi tập còn lại đã hủy.",
	}, therapists...)
}

type ClosureDecisionInput struct {
	rest.ID
	Body struct {
		IsApproved bool   `json:"is_approved"`
		Note       string `json:"note" minLength:"1" pattern:"\\S" maxLength:"2000" doc:"Why, or what the clinic does next"`
	}
}

// decideClosure is the second side. The main doctor decides their own request only when nobody else may.
func (f *Feature) decideClosure(ctx context.Context, acc *ent.Account, in *ClosureDecisionInput) (*rest.Body[closureBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closureJudge)
	if err != nil {
		return nil, err
	}
	doctorID, err := care.MainDoctorID(ctx, f.DB, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	isSelfApproval := acc.ID == doctorID
	if isSelfApproval {
		judges, err := f.HolderIDs(ctx, f.DB, rbac.ClosuresDecide)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(judges, func(id int64) bool { return id != doctorID && id != care.Or0(cs.Patient.AccountID) }) {
			return nil, f.Refuse(ctx, acc, cs.Patient, "episode", cs.Episode.ID)
		}
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		open, err := openClosure(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		if open == nil || open.Status != episodeclosure.StatusPending {
			wanted := []episodeclosure.Status{episodeclosure.StatusRejected}
			if in.Body.IsApproved {
				wanted = []episodeclosure.Status{episodeclosure.StatusApproved, episodeclosure.StatusClosed}
			}
			last, err := db.EpisodeClosure.Query().Where(episodeclosure.EpisodeIDEQ(cs.Episode.ID)).
				Order(ent.Desc(episodeclosure.FieldID)).First(ctx)
			if err != nil && !ent.IsNotFound(err) {
				return err
			}
			if err == nil && care.Or0(last.DecidedBy) == acc.ID && slices.Contains(wanted, last.Status) {
				return nil
			}
			return rest.Refuse("wrong_state", "Không có yêu cầu nào đang chờ duyệt ở đây.")
		}
		if in.Body.IsApproved && !f.isDue(open) {
			return rest.Refuse("closing", "Thời hạn thông báo vẫn đang chạy.")
		}
		// Somebody may have felt unwell during the notice.
		if in.Body.IsApproved {
			if err := f.settleAlert(ctx, db, actor, cs, open.Reason); err != nil {
				return err
			}
		}
		if isSelfApproval {
			if err := f.Log(ctx, db, actor, cs, "episode_closure.decided_by_doctor", "episode_closure", open.ID); err != nil {
				return err
			}
		}
		update := open.Update().SetDecidedBy(acc.ID).SetDecisionNote(strings.TrimSpace(in.Body.Note)).SetDecidedAt(f.Now())
		if !in.Body.IsApproved {
			if err := update.SetStatus(episodeclosure.StatusRejected).Exec(ctx); err != nil {
				return err
			}
			return f.keepTreating(ctx, db, actor, cs, open, "episode_closure.rejected", "Không duyệt đóng đợt điều trị")
		}
		if err := f.Log(ctx, db, actor, cs, "episode_closure.approved", "episode_closure", open.ID); err != nil {
			return err
		}
		if open.Reason != episodeclosure.ReasonDoctorStopped {
			if open, err = update.Save(ctx); err != nil {
				return err
			}
			return f.end(ctx, db, actor, cs, open)
		}
		days, err := settings.Number(ctx, db, "discontinuation_notice_days")
		if err != nil {
			return err
		}
		dueOn := f.Today().AddDate(0, 0, days)
		if err := update.SetStatus(episodeclosure.StatusApproved).SetDueOn(dueOn).Exec(ctx); err != nil {
			return err
		}
		err = f.Tell(ctx, db, care.Notice{
			Type: "episode_closure.approved", Title: "Đã duyệt ngừng điều trị",
			Body: "Bạn đóng được đợt điều trị từ ngày " + dueOn.Format("02/01/2006") + ".",
		}, doctorID)
		if err != nil {
			return err
		}
		return f.tellPatientItEnds(ctx, db, cs, "Đợt điều trị sắp kết thúc",
			"Bác sĩ sẽ ngừng điều trị từ ngày "+dueOn.Format("02/01/2006")+". Hãy liên hệ phòng khám để biết lý do và nơi điều trị tiếp.")
	})
	if err != nil {
		return nil, err
	}
	return f.lastClosure(ctx, cs.Episode.ID)
}

// withdrawClosure: the patient came back, so the treatment goes on.
func (f *Feature) withdrawClosure(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	cs, err := f.Case(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closer,
		care.Party{Relation: care.Staff, Permission: rbac.AppointmentsManage})
	if err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		open, err := openClosure(ctx, db, cs.Episode.ID)
		if err != nil || open == nil {
			return err
		}
		if open.Reason == episodeclosure.ReasonDoctorStopped && !actor.Is(care.MainDoctor) && !f.Checker.IsSuperAdmin(acc) {
			return rest.Refuse("wrong_state", "Chỉ bác sĩ chính mới có thể rút lại yêu cầu này.")
		}
		if err := open.Update().SetStatus(episodeclosure.StatusWithdrawn).Exec(ctx); err != nil {
			return err
		}
		return f.keepTreating(ctx, db, actor, cs, open, "episode_closure.withdrawn", "Người bệnh điều trị tiếp")
	})
}

// keepTreating tells the main doctor, and has the reception book the patient again.
func (f *Feature) keepTreating(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, c *ent.EpisodeClosure, action, title string,
) error {
	if err := f.Log(ctx, db, actor, cs, action, "episode_closure", c.ID); err != nil {
		return err
	}
	doctorID, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	err = f.Tell(ctx, db, care.Notice{
		Type: action, Title: title, Body: "Đợt điều trị vẫn đang mở. Mở ứng dụng để xem.",
	}, doctorID)
	if err != nil || c.Reason == episodeclosure.ReasonDoctorStopped {
		return err
	}
	return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindRebook, care.About{EpisodeID: cs.Episode.ID})
}

// listClosures shows what waits for approval now, without the caller's own record.
func (f *Feature) listClosures(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[closuresBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClosuresDecide); err != nil {
		return nil, err
	}
	if err := f.LogListView(ctx, acc, "episode_closures"); err != nil {
		return nil, err
	}
	rows, err := withPeople(f.DB.EpisodeClosure.Query()).Where(
		episodeclosure.StatusEQ(episodeclosure.StatusPending),
		episodeclosure.Or(episodeclosure.DueOnIsNil(), episodeclosure.DueOnLTE(f.Today())),
		episodeclosure.HasEpisodeWith(treatmentepisode.HasPatientWith(care.NotOwn(acc.ID))),
	).Order(ent.Asc(episodeclosure.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ClosureDTO, len(rows))
	for i, row := range rows {
		out[i] = f.toClosureDTO(row)
	}
	return rest.OK(closuresBody{out})
}

// RemindClosures says once that a notice has run out: to those who approve, or to the doctor who may stop now.
func (f *Feature) RemindClosures(ctx context.Context) error {
	due, err := f.DB.EpisodeClosure.Query().
		Where(isOpenClosure, episodeclosure.IsDueToldEQ(false), episodeclosure.DueOnLTE(f.Today())).All(ctx)
	if err != nil {
		return err
	}
	for _, c := range due {
		err := f.InTx(ctx, func(db *ent.Client) error {
			// Skip one that ended, or that another server told about, in the meantime.
			told, err := db.EpisodeClosure.Update().
				Where(episodeclosure.IDEQ(c.ID), episodeclosure.StatusEQ(c.Status), episodeclosure.IsDueToldEQ(false)).
				SetIsDueTold(true).Save(ctx)
			if err != nil || told == 0 {
				return err
			}
			if c.Status == episodeclosure.StatusPending {
				return f.tellJudges(ctx, db)
			}
			doctorID, err := care.MainDoctorID(ctx, db, c.EpisodeID)
			if err != nil {
				return err
			}
			return f.Tell(ctx, db, care.Notice{
				Type: "episode_closure.due", Title: "Đã đến ngày ngừng điều trị", Body: "Mở hồ sơ người bệnh để ký tóm tắt và đóng đợt.",
			}, doctorID)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) lastClosure(ctx context.Context, episodeID uuid.UUID) (*rest.Body[closureBody], error) {
	last, err := withPeople(f.DB.EpisodeClosure.Query()).Where(episodeclosure.EpisodeIDEQ(episodeID)).
		Order(ent.Desc(episodeclosure.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return rest.OK(closureBody{})
	}
	if err != nil {
		return nil, err
	}
	dto := f.toClosureDTO(last)
	return rest.OK(closureBody{&dto})
}

// showClosure is for whoever may read the record: the next doctor of the same patient too.
func (f *Feature) showClosure(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[closureBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Therapist, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.RoadmapsViewAll}, closureJudge)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "episode", cs.Episode.ID); err != nil {
		return nil, err
	}
	return f.lastClosure(ctx, cs.Episode.ID)
}

// startHospitalStay interrupts the treatment: nothing is booked or trained until the main doctor has examined the
// patient again and found outpatient treatment safe.
func (f *Feature) startHospitalStay(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	cs, err := f.Case(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closer)
	if err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		if cs.Episode.HospitalizedAt != nil {
			return nil
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		if err := f.Bookings.StopTreatment(ctx, db, actor, cs); err != nil {
			return err
		}
		// Whoever is in hospital hasn't left, and needs the next examination booked.
		err := db.EpisodeClosure.Update().Where(episodeclosure.EpisodeIDEQ(cs.Episode.ID), isOpenClosure).
			SetStatus(episodeclosure.StatusWithdrawn).Exec(ctx)
		if err != nil {
			return err
		}
		if err := db.TreatmentEpisode.UpdateOneID(cs.Episode.ID).SetHospitalizedAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "episode.hospital_stay_started", "episode", cs.Episode.ID); err != nil {
			return err
		}
		therapists, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "episode.hospital_stay", Title: "Người bệnh đang nằm viện",
			Body: "Các buổi tập đã hủy cho đến khi bác sĩ khám lại. Mở ứng dụng để xem.",
		}, therapists...)
	})
}
