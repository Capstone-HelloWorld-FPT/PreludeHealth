import type { DecisionMaker } from "./api/patients"

const kinds: Record<DecisionMaker["kind"], string> = {
  patient: "Người bệnh",
  representative: "Người đại diện",
  temporary_signer: "Người nhà ký tạm",
  clinic: "Trưởng khoa quyết định",
  nobody: "Chưa có ai",
}

export function deciderOf({ kind, name }: DecisionMaker) {
  const isSomebodyElse =
    kind === "representative" || kind === "temporary_signer"
  return isSomebodyElse && name
    ? `${name} (${kinds[kind].toLowerCase()})`
    : kinds[kind]
}
