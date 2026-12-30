package delegations

import (
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

func TestDelegationsThatFollowEachOtherAreOneAbsence(t *testing.T) {
	day := care.ParseDay
	lent := func(first, last string) *ent.HeadDelegation {
		return &ent.HeadDelegation{StartsAt: care.StartOf(day(first)), EndsAt: care.StartOf(day(last).AddDate(0, 0, 1))}
	}
	revoked := lent("2027-08-01", "2027-12-31")
	at := care.StartOf(day("2027-08-10")).Add(time.Hour)
	revoked.RevokedAt = &at
	neverBegan := lent("2027-06-11", "2027-07-31")
	before := care.StartOf(day("2027-06-01"))
	neverBegan.RevokedAt = &before
	all := []*ent.HeadDelegation{
		lent("2027-03-02", "2027-04-30"), lent("2027-01-01", "2027-03-01"), lent("2027-06-01", "2027-06-10"), revoked, neverBegan,
	}
	for on, want := range map[string]int{"2027-01-01": 120, "2027-03-02": 120, "2027-06-01": 10, "2027-08-05": 10, "2027-05-15": 1} {
		if got := absenceAround(all, day(on)).days(); got != want {
			t.Errorf("around %s: %d days, want %d", on, got, want)
		}
	}
}
