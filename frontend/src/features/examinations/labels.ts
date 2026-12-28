import type { Examination } from "./api/examinations"

export const strokeTypeLabels: Record<
  NonNullable<Examination["stroke_type"]>,
  string
> = {
  ischemic: "Nhồi máu não",
  hemorrhagic: "Xuất huyết não",
  unknown: "Chưa rõ",
}

export const sideLabels: Record<
  NonNullable<Examination["affected_side"]>,
  string
> = { left: "Trái", right: "Phải", bilateral: "Cả hai bên" }

export const timeStageLabels: Record<
  NonNullable<Examination["time_stage"]>,
  string
> = {
  hyperacute: "Dưới 24 giờ",
  early_recovery: "Hồi phục sớm",
  late_recovery: "Hồi phục muộn",
  chronic: "Mạn tính",
}

/** What decides which exercises are safe. */
export const factors = [
  { code: "can_sit", label: "Ngồi không cần hỗ trợ" },
  { code: "keeps_balance", label: "Giữ được thăng bằng" },
  { code: "can_stand", label: "Đứng được" },
  { code: "follows_commands", label: "Làm theo được hướng dẫn" },
  { code: "arms_bear_weight", label: "Hai tay chịu được lực" },
  {
    code: "orthostatic_hypotension",
    label: "Hạ huyết áp khi đứng",
  },
  { code: "unstable_heart_disease", label: "Bệnh tim chưa ổn định" },
  { code: "unhealed_fracture", label: "Gãy xương chưa lành" },
]

export const regionLabels: Record<string, string> = {
  arm: "Tay",
  leg: "Chân",
  trunk: "Thân mình",
}

export const answerLabels: Record<string, string> = { yes: "Có", no: "Không" }
