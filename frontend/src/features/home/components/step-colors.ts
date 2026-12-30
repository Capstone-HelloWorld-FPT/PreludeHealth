import type { Step } from "../steps"

export const segmentColors: Record<Step["state"], string> = {
  done: "bg-lagoon",
  current: "bg-lagoon/50",
  upcoming: "bg-muted",
}
