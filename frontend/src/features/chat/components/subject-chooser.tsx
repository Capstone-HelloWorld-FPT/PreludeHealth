import { Choice } from "@/features/home"

import type { AskedPatient } from "../types"

const refusals = {
  not_agreed: "Người bệnh này chưa đồng ý dùng hỏi đáp AI.",
  not_shared: "Người bệnh này chưa chia sẻ quyền hỏi đáp AI với bạn.",
}

export function SubjectChooser({
  patients,
  value,
  onChange,
}: {
  patients: Array<AskedPatient>
  value: string | null
  onChange: (patientId: string) => void
}) {
  const chosen = patients.find((patient) => patient.id === value)

  return (
    <div className="mx-auto w-full max-w-3xl px-1 md:px-3">
      <Choice
        label="Đang hỏi về"
        options={Object.fromEntries(
          patients.map((patient) => [patient.id, patient.full_name])
        )}
        value={value}
        onChange={onChange}
      />
      {chosen?.reason && (
        <p className="px-3 pb-1 text-xs text-muted-foreground">
          {refusals[chosen.reason]}
        </p>
      )}
    </div>
  )
}
