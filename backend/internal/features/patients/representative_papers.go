package patients

import (
	"slices"

	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/rest"
)

var papersOf = map[representative.Kind]struct{ child, adult []representative.PaperKind }{
	representative.KindPatientChosen: {adult: []representative.PaperKind{representative.PaperKindPatientLetter}},
	representative.KindFamilyChosen:  {adult: []representative.PaperKind{representative.PaperKindFamilyLetter}},
	representative.KindLegal: {
		child: []representative.PaperKind{
			representative.PaperKindBirthCertificate, representative.PaperKindGuardianshipDecision, representative.PaperKindCourtDecision,
		},
		adult: []representative.PaperKind{
			representative.PaperKindPowerOfAttorney, representative.PaperKindGuardianshipDecision, representative.PaperKindCourtDecision,
		},
	},
	representative.KindOrganization: {
		child: []representative.PaperKind{representative.PaperKindOrganizationLetter, representative.PaperKindGuardianshipDecision},
		adult: []representative.PaperKind{representative.PaperKindOrganizationLetter, representative.PaperKindGuardianshipDecision},
	},
}

func checkPapers(kind representative.Kind, paper representative.PaperKind, isChild bool) error {
	accepted := papersOf[kind].adult
	if isChild {
		accepted = papersOf[kind].child
	}
	if isChild && len(accepted) == 0 {
		return rest.Invalid("kind", "Người bệnh dưới 18 tuổi chỉ có người đại diện theo pháp luật hoặc của tổ chức.")
	}
	if !slices.Contains(accepted, paper) {
		return rest.Invalid("paper_kind", "Giấy tờ không đúng với loại người đại diện.")
	}
	return nil
}

func isChosenByOthers(kind representative.Kind) bool {
	return kind == representative.KindFamilyChosen || kind == representative.KindOrganization
}
