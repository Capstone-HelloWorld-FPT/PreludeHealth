import type {
  GuidelineKind,
  GuidelineValidity,
  RevisionStatus,
} from "../../types"

export const KIND_LABELS: Record<GuidelineKind, string> = {
  treatment: "Chẩn đoán và điều trị",
  procedure: "Quy trình kỹ thuật",
}

export const VALIDITY_LABELS: Record<GuidelineValidity, string> = {
  in_force: "Đang có hiệu lực",
  upcoming: "Chưa có hiệu lực",
  replaced: "Đã thay thế",
}

export const REVISION_LABELS: Record<RevisionStatus, string> = {
  draft: "Đang soạn trong Studio",
  in_review: "Chờ duyệt",
  approved: "Sẵn sàng ban hành",
  published: "Đã ban hành",
  archived: "Đã lưu trữ",
}

export const pages = (first: number, last: number) =>
  first === last ? `trang ${first}` : `trang ${first}–${last}`

export const count = (total: number, noun: string) => `${total} ${noun}`
