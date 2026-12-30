import { dataRequestAboutLabels } from "@/features/home"
import type { DataRequest, DataRequestAbout } from "@/features/home"

export function partsOf(subject: DataRequest["subject"]) {
  const parts: Array<DataRequestAbout> =
    subject === "patient"
      ? ["administrative", "clinical", "files"]
      : ["account", "files"]
  return Object.fromEntries(
    parts.map((part) => [part, dataRequestAboutLabels[part]])
  ) as Record<DataRequestAbout, string>
}
