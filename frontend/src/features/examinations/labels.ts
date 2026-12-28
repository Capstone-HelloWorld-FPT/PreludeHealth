import type { Examination } from "./api/examinations"

export const strokeTypeLabels: Record<
  NonNullable<Examination["stroke_type"]>,
  string
> = {
  ischemic: "Ischemic",
  hemorrhagic: "Hemorrhagic",
  unknown: "Not known",
}

export const sideLabels: Record<
  NonNullable<Examination["affected_side"]>,
  string
> = { left: "Left", right: "Right", bilateral: "Both" }

export const timeStageLabels: Record<
  NonNullable<Examination["time_stage"]>,
  string
> = {
  hyperacute: "Under 24 hours",
  early_recovery: "Early recovery",
  late_recovery: "Late recovery",
  chronic: "Chronic",
}

/** What decides which exercises are safe. */
export const factors = [
  { code: "can_sit", label: "Sits without help" },
  { code: "keeps_balance", label: "Keeps their balance" },
  { code: "can_stand", label: "Can stand" },
  { code: "follows_commands", label: "Follows instructions" },
  { code: "arms_bear_weight", label: "Both arms bear weight" },
  {
    code: "orthostatic_hypotension",
    label: "Blood pressure drops on standing",
  },
  { code: "unstable_heart_disease", label: "Unstable heart disease" },
  { code: "unhealed_fracture", label: "Fracture that hasn't healed" },
]

export const regionLabels: Record<string, string> = {
  arm: "Arm",
  leg: "Leg",
  trunk: "Trunk",
}

export const answerLabels: Record<string, string> = { yes: "Yes", no: "No" }
