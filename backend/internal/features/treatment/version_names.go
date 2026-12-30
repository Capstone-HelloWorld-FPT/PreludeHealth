package treatment

import (
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
)

const nameMaxLength = 100

func defaultVersionName(draftedAt time.Time, doctor string) string {
	plain := strings.Map(func(r rune) rune {
		switch {
		case r == 'đ':
			return 'd'
		case r == 'Đ':
			return 'D'
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			return r
		}
		return -1
	}, norm.NFD.String(doctor))
	name := []rune(care.InClinicTime(draftedAt).Format("20060102150405") + "_LoTrinh_" + plain)
	return string(name[:min(len(name), nameMaxLength)])
}

func nameAfterSaving(draft *ent.RoadmapVersion, doctor *ent.Account, asked *string) *string {
	if asked == nil {
		return draft.Name
	}
	name := strings.TrimSpace(*asked)
	if name == "" {
		name = defaultVersionName(waitingSince(draft), care.AccountName(doctor))
	}
	return &name
}
