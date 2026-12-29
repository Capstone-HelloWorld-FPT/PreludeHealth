import type { PaperKind, RepresentativeKind } from "./api/patients"

export const representativeKindLabels: Record<RepresentativeKind, string> = {
  patient_chosen: "Người bệnh tự chọn",
  family_chosen: "Gia đình chọn",
  legal: "Theo pháp luật hoặc ủy quyền",
  organization: "Của tổ chức chăm sóc",
}

export const paperLabels: Record<PaperKind, string> = {
  patient_letter: "Giấy xác nhận do người bệnh ký",
  family_letter: "Giấy xác nhận do gia đình ký",
  power_of_attorney: "Văn bản ủy quyền",
  birth_certificate: "Giấy khai sinh",
  guardianship_decision: "Quyết định giám hộ",
  court_decision: "Quyết định của tòa án",
  organization_letter: "Giấy của tổ chức cử người",
}

type Papers = Partial<Record<RepresentativeKind, Array<PaperKind>>>

const papersForAdult: Papers = {
  patient_chosen: ["patient_letter"],
  family_chosen: ["family_letter"],
  legal: ["power_of_attorney", "guardianship_decision", "court_decision"],
  organization: ["organization_letter", "guardianship_decision"],
}

const papersForChild: Papers = {
  legal: ["birth_certificate", "guardianship_decision", "court_decision"],
  organization: ["organization_letter", "guardianship_decision"],
}

export const papersFor = (isChild: boolean) =>
  isChild ? papersForChild : papersForAdult
