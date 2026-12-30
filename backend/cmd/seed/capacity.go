package main

import (
	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/platform/care"
)

func (s *seeder) addPatientsWhoDoNotDecide() error {
	desk := s.accounts["letan@example.test"]
	doctor := s.accounts["bacsi1@example.test"]
	sixteenYearsAgo := care.DateOf(s.now).AddDate(-16, 0, 0)
	flagged := s.db.Patient.Create().SetFirstName("Vinh").SetLastName("Lý").SetDateOfBirth(care.ParseDay("1952-03-09")).
		SetBiologicalSex(patient.BiologicalSexMale).SetPhone("0900000110").SetCreatedBy(desk).
		SetCapacityFlaggedAt(s.now).SetCapacityFlaggedBy(desk).SetCapacityFlagSource(patient.CapacityFlagSourceReception)
	child := s.db.Patient.Create().SetFirstName("An").SetLastName("Võ").SetDateOfBirth(sixteenYearsAgo).
		SetBiologicalSex(patient.BiologicalSexFemale).SetPhone("0900000111").SetCreatedBy(desk)

	for _, create := range []*ent.PatientCreate{flagged, child} {
		person, err := create.Save(s.ctx)
		if err != nil {
			return err
		}
		admitted := s.now.AddDate(0, 0, -5)
		episode, err := s.db.TreatmentEpisode.Create().SetPatientID(person.ID).SetConditionCode("I63").SetAdmittedAt(admitted).
			Save(s.ctx)
		if err != nil {
			return err
		}
		err = s.db.Assignment.Create().SetEpisodeID(episode.ID).SetDoctorID(doctor).SetStartedAt(admitted).SetCreatedBy(desk).
			Exec(s.ctx)
		if err != nil {
			return err
		}
	}
	return nil
}
