export type Step = {
  label: string
  state: "done" | "current" | "upcoming"
  note?: string
}

export function currentIndexOf(steps: Array<Step>) {
  const current = steps.findIndex((step) => step.state === "current")
  return current === -1 ? steps.length - 1 : current
}
