package staffing

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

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
		return f.beginHospitalStay(ctx, db, actor, cs)
	})
}

func (f *Feature) recordTransfer(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	examination, err := f.DB.ClinicalRecord.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, examination.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, isMainDoctor, err := f.Find(ctx, acc, cs.Patient, closer)
	if err != nil {
		return nil, err
	}
	if !isMainDoctor {
		author := care.Party{Relation: care.CoveringDoctor, Permission: rbac.VisitsManage}
		actor, err = f.RequireAuthor(ctx, acc, cs.Patient, "clinical_record", examination.ID, examination.CreatedBy, author)
		if err != nil {
			return nil, err
		}
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		if cs.Episode.HospitalizedAt != nil {
			return nil
		}
		if err := f.Treatment.RequireCurrentEmergency(ctx, db, examination); err != nil {
			return err
		}
		if err := f.beginHospitalStay(ctx, db, actor, cs); err != nil || isMainDoctor {
			return err
		}
		doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "episode.hospital_stay", Title: "Người bệnh đã chuyển viện",
			Body: "Một người bệnh của bạn đã được chuyển viện. Mở ứng dụng để xem.",
		}, doctor)
	})
}

// beginHospitalStay interrupts the treatment: nothing is booked or trained until the main doctor has examined the
// patient again and found outpatient treatment safe. The caller holds the lock on the episode.
func (f *Feature) beginHospitalStay(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case) error {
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
	if err := db.TreatmentEpisode.UpdateOneID(cs.Episode.ID).SetHospitalizedAt(f.Now()).SetIsLongStayTold(false).Exec(ctx); err != nil {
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
}
