package demo

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/platform/care"
)

type Caregivers struct {
	Ports *care.Ports
	Links []string
}

type madeUpLink struct {
	caregiverID int64
	patientID   uuid.UUID
	groups      []care.Group
}

func (c Caregivers) WhoMaySee(ctx context.Context, db *ent.Client, patientID uuid.UUID, group care.Group) ([]int64, error) {
	links, err := c.matching(ctx, db, func(link madeUpLink) bool {
		return link.patientID == patientID && slices.Contains(link.groups, group)
	})
	if err != nil || len(links) == 0 || !c.isSharingAgreed(ctx, db, patientID) {
		return nil, err
	}
	return caregiverIDs(links), nil
}

func (c Caregivers) LinksOf(ctx context.Context, db *ent.Client, accountID int64) ([]care.CaregiverLink, error) {
	links, err := c.matching(ctx, db, func(link madeUpLink) bool { return link.caregiverID == accountID })
	if err != nil {
		return nil, err
	}
	var held []care.CaregiverLink
	for _, link := range links {
		shared := care.CaregiverLink{PatientID: link.patientID}
		if c.isSharingAgreed(ctx, db, link.patientID) {
			shared.Groups = link.groups
		}
		held = append(held, shared)
	}
	return held, nil
}

func (c Caregivers) LinkedTo(ctx context.Context, db *ent.Client, patientID uuid.UUID) ([]int64, error) {
	links, err := c.matching(ctx, db, func(link madeUpLink) bool { return link.patientID == patientID })
	return caregiverIDs(links), err
}

func (c Caregivers) isSharingAgreed(ctx context.Context, db *ent.Client, patientID uuid.UUID) bool {
	agreed, err := c.Ports.Consents.Agrees(ctx, db, patientID, care.SharingPurpose)
	if err != nil {
		slog.WarnContext(ctx, "nobody could say whether the patient agreed to share", "err", err)
		return false
	}
	return agreed
}

func (c Caregivers) matching(ctx context.Context, db *ent.Client, isWanted func(madeUpLink) bool) ([]madeUpLink, error) {
	var wanted []madeUpLink
	for _, entry := range c.Links {
		link, isUsable, err := readLink(ctx, db, entry)
		if err != nil {
			return nil, err
		}
		if isUsable && isWanted(link) {
			wanted = append(wanted, link)
		}
	}
	return wanted, nil
}

func readLink(ctx context.Context, db *ent.Client, entry string) (madeUpLink, bool, error) {
	parts := strings.Split(entry, ":")
	if len(parts) != 3 {
		return madeUpLink{}, false, nil
	}
	caregiver, err := db.Account.Query().Where(account.EmailEQ(parts[0])).Only(ctx)
	if ent.IsNotFound(err) {
		return madeUpLink{}, false, nil
	}
	if err != nil {
		return madeUpLink{}, false, err
	}
	patientAccount, err := db.Account.Query().Where(account.EmailEQ(parts[1])).Only(ctx)
	if ent.IsNotFound(err) {
		return madeUpLink{}, false, nil
	}
	if err != nil {
		return madeUpLink{}, false, err
	}
	person, err := db.Patient.Query().Where(patient.AccountIDEQ(patientAccount.ID)).Only(ctx)
	if ent.IsNotFound(err) {
		return madeUpLink{}, false, nil
	}
	if err != nil {
		return madeUpLink{}, false, err
	}
	link := madeUpLink{caregiverID: caregiver.ID, patientID: person.ID}
	for name := range strings.SplitSeq(parts[2], "+") {
		if name != "" {
			link.groups = append(link.groups, care.Group(name))
		}
	}
	return link, true, nil
}

func caregiverIDs(links []madeUpLink) []int64 {
	var ids []int64
	for _, link := range links {
		ids = append(ids, link.caregiverID)
	}
	return ids
}
