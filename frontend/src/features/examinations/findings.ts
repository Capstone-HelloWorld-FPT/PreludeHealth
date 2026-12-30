import { limbLabels } from "@/features/home"
import type { Limb } from "@/features/home"

import type { Finding } from "./api/examinations"

type Place = "patient" | "regions" | "limbs" | "arms"

export type Question = {
  code: string
  label: string
  place: Place
}

const about =
  (place: Place) =>
  (code: string, label: string): Question => ({ code, label, place })
const patient = about("patient")
const regions = about("regions")
const limb = about("limbs")
const arm = about("arms")

/** What decides which exercises are safe. The API has the same codes. */
export const questionGroups: Array<{
  title: string
  questions: Array<Question>
}> = [
  {
    title: "Vận động",
    questions: [
      patient("can_sit", "Tự ngồi được"),
      patient("keeps_sitting_balance", "Giữ thăng bằng khi ngồi"),
      patient("keeps_balance", "Giữ được thăng bằng"),
      patient("can_stand", "Đứng được"),
      patient("follows_commands", "Làm theo được hướng dẫn"),
      patient("cooperates", "Hợp tác khi tập"),
      patient("cognitive_impairment", "Rối loạn hoặc suy giảm nhận thức"),
      patient("controls_movement", "Điều khiển được cử động"),
      patient(
        "extends_wrist_and_fingers",
        "Bên liệt duỗi được cổ tay 20 độ và ngón tay 10 độ"
      ),
      arm("arm_bears_weight", "Tay chịu được lực"),
      limb("muscle_strength", "Cơ lực"),
      limb("spasticity", "Co cứng"),
      limb("reduced_sensation", "Giảm cảm giác"),
    ],
  },
  {
    title: "Tim mạch và bệnh cấp",
    questions: [
      patient("orthostatic_hypotension", "Hạ huyết áp khi đứng"),
      patient("acute_myocardial_infarction", "Nhồi máu cơ tim cấp"),
      patient("unstable_angina", "Đau thắt ngực không ổn định"),
      patient("heart_failure", "Suy tim"),
      patient("hypertensive_crisis", "Cơn tăng huyết áp"),
      patient("unstable_heart_disease", "Bệnh tim chưa ổn định"),
      patient("acute_illness_phase", "Đang trong giai đoạn cấp của bệnh"),
    ],
  },
  {
    title: "Xương, khớp và da",
    questions: [
      regions("unhealed_fracture", "Gãy xương chưa liền"),
      regions("recent_injury", "Chấn thương mới trong 1–2 ngày"),
      regions("unhealed_injury", "Chấn thương chưa bình phục"),
      regions("joint_dislocation", "Trật khớp chưa xử trí"),
      regions(
        "joint_inflammation",
        "Khớp viêm, lao khớp, tràn dịch hoặc tràn máu"
      ),
      patient("spinal_deformity", "Vẹo cột sống hoặc gù lưng"),
      regions("open_wound", "Vết thương chưa liền"),
      regions("pressure_ulcer", "Loét do tì đè"),
      regions("recent_surgery", "Mới mổ"),
    ],
  },
]

export const rareQuestions = [
  patient("holds_posture", "Giữ được tư thế cần cho bài tập"),
  patient("headache_or_dizziness", "Đau đầu, chóng mặt"),
  patient("shock", "Choáng, trụy tim mạch"),
  patient("bleeding_risk", "Nguy cơ chảy máu"),
  patient("acute_respiratory_failure", "Suy hô hấp cấp"),
  patient("severe_internal_disease", "Bệnh nội khoa nặng chưa kiểm soát"),
  patient("spinal_instability", "Nguy cơ trật cột sống"),
  patient("disc_herniation", "Thoát vị đĩa đệm"),
  patient("severe_osteoporosis", "Nghi loãng xương nặng"),
  patient("pseudohypertrophic_atrophy", "Teo cơ giả phì đại"),
  patient("nasopharyngeal_cancer", "Ung thư vòm họng tiến triển"),
  patient("electrode_allergy", "Dị ứng điện cực"),
  regions("movement_may_harm", "Cử động có thể gây tổn thương thêm"),
  regions("bony_joint_block", "Khối xương làm hạn chế khớp"),
  regions("acute_movement_pain", "Đau nhói khi cử động"),
  regions("hematoma", "Máu tụ"),
  regions("edema", "Phù mô mềm"),
  regions("protective_contracture", "Co cứng đang giúp giữ vững khớp"),
]

export const retiredQuestions = [
  patient("arms_bear_weight", "Hai tay chịu được lực"),
]

export const allQuestions = [
  ...questionGroups.flatMap(({ questions }) => questions),
  ...rareQuestions,
]

export const limbsOf = ({ place }: Question) =>
  (Object.keys(limbLabels) as Array<Limb>).filter(
    (region) => place !== "arms" || region.endsWith("arm")
  )

export const regionLabels = {
  ...limbLabels,
  spine: "Cột sống",
  pelvis: "Xương chậu, mông",
  chest: "Ngực",
  head: "Đầu",
}

const roughRegionLabels = { arm: "Tay", leg: "Chân", trunk: "Thân mình" }

export type Answers = Partial<Record<string, string>>

export const answerKey = (code: string, place: string) => `${code}:${place}`

export type FindingInput = {
  factor_code: string
  answer: string
  body_region?: string
  grade?: number
}

function toFinding(question: Question, answers: Answers) {
  const { code, place } = question
  if (place === "limbs" || place === "arms") {
    return limbsOf(question).flatMap((region): Array<FindingInput> => {
      const answer = answers[answerKey(code, region)]
      if (!answer) return []
      const finding = { factor_code: code, body_region: region }
      return code === "muscle_strength"
        ? [{ ...finding, answer: "graded", grade: Number(answer) }]
        : [{ ...finding, answer }]
    })
  }

  const answer = answers[code]
  if (!answer) return []
  if (place === "regions" && answer === "yes") {
    return Object.keys(regionLabels)
      .filter((region) => answers[answerKey(code, region)])
      .map((region) => ({ factor_code: code, answer, body_region: region }))
  }
  const grade = answers[answerKey(code, "grade")]
  const hasGrade = answer === "yes" && grade
  return [{ factor_code: code, answer, ...(hasGrade && { grade: +grade }) }]
}

export const toFindings = (answers: Answers) =>
  allQuestions.flatMap((question) => toFinding(question, answers))

const answerLabels: Partial<Record<string, string>> = { yes: "Có", no: "Không" }

export function describeFinding(findings: Array<Finding>, code: string) {
  const labels: Partial<Record<string, string>> = {
    ...regionLabels,
    ...roughRegionLabels,
  }
  const texts = findings
    .filter(({ factor_code }) => factor_code === code)
    .map(({ answer, body_region, grade }) => {
      const region = body_region && (labels[body_region] ?? body_region)
      if (answer === "graded") return `${region} bậc ${grade}`
      const text = answerLabels[answer] ?? answer
      const degree = grade === null ? "" : ` độ ${grade}`
      return region ? `${text}, ${region.toLowerCase()}` : `${text}${degree}`
    })
  return texts.length > 0 ? texts.join(" · ") : null
}
