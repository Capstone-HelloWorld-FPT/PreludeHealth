export type Step = {
  label: string
  state: "done" | "current" | "upcoming"
  note?: string
}

export function currentStepOf(steps: Array<Step>) {
  const current = steps.findIndex((step) => step.state === "current")
  const index = current === -1 ? steps.length - 1 : current
  return `Bước ${index + 1}/${steps.length}: ${steps[index].label}`
}
