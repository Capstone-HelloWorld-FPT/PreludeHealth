package complaints

import (
	"regexp"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

var phoneNumber = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

func setWish(create *ent.ComplaintCreate, via string, contact *string) error {
	written := strings.TrimSpace(care.Or0(contact))
	create.SetWantedVia(complaint.WantedVia(via))
	switch via {
	case "phone":
		if !phoneNumber.MatchString(strings.NewReplacer(" ", "", ".", "", "-", "").Replace(written)) {
			return rest.Invalid("wanted_contact", "Hãy nhập số điện thoại để phòng khám gọi lại.")
		}
		create.SetWantedContact(written)
	case "paper":
		if written != "" {
			create.SetWantedContact(written)
		}
	}
	return nil
}
