import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import {
  RequiredNote,
  BackButton,
  Choice,
  FormError,
  Group,
  GroupNote,
  TextField,
  checkFields,
  dayOf,
  formatBirthDate,
  useChange,
  titled,
} from "@/features/home"

import { patientQueries } from "../api/patients"

type Answer = "yes" | "no"

export function CapacityForm({
  patientId,
  onEmergency,
  onDone,
  onCancel,
}: {
  patientId: string
  onEmergency?: () => void
  onDone: () => void
  onCancel: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [answer, setAnswer] = useState<Answer | null>(null)
  const [reason, setReason] = useState("")
  const save = useChange({ success: "Đã lưu đánh giá.", onDone })

  return (
    <>
      <div className="mt-4 px-3">
        <BackButton onBack={onCancel} />
      </div>
      <Group title="Đánh giá khả năng tự quyết">
        <form
          className="space-y-4"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            if (!checkFields(event.currentTarget.elements)) return
            save.mutate({
              method: "POST",
              path: `/api/patients/${patientId}/capacity-assessments`,
              body: {
                client_key: clientKey,
                can_decide: answer === "yes",
                reason: reason.trim(),
              },
            })
          }}
        >
          <Choice<Answer>
            label="Người bệnh tự quyết được việc điều trị?"
            options={{ yes: "Có", no: "Không" }}
            value={answer}
            required
            error="Hãy chọn Có hoặc Không."
            onChange={setAnswer}
          />
          <div className="px-3">
            <TextField
              label="Lý do"
              required
              error="Hãy nhập lý do."
              value={reason}
              onChange={setReason}
            />
          </div>
          {answer === "no" && (
            <GroupNote>Lễ tân sẽ được giao việc tìm người đại diện.</GroupNote>
          )}
          <FormError error={save.error} />
          <RequiredNote />
          <div className="flex flex-wrap justify-end gap-2 px-3">
            {onEmergency && (
              <Button
                type="button"
                variant="destructive"
                className="mr-auto"
                onClick={onEmergency}
              >
                Cấp cứu, khám ngay
              </Button>
            )}
            <Button type="submit" disabled={save.isPending}>
              Lưu đánh giá
            </Button>
          </div>
        </form>
      </Group>
    </>
  )
}

export function CapacityHistory({ patientId }: { patientId: string }) {
  const assessments = useQuery(patientQueries.assessments(patientId))
  if (!assessments.data?.length) return null
  return (
    <Group title="Khả năng tự quyết" count={assessments.data.length}>
      <ul>
        {assessments.data.map((assessment) => (
          <li
            key={assessment.id}
            className="flex min-h-9 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
          >
            <span className="w-20 text-muted-foreground tabular-nums">
              {formatBirthDate(dayOf(assessment.assessed_at))}
            </span>
            <span className="font-medium">
              {assessment.can_decide ? "Tự quyết được" : "Không tự quyết được"}
            </span>
            <span className="text-muted-foreground">{assessment.reason}</span>
            <span className="ml-auto text-muted-foreground">
              {titled(assessment.assessed_by.full_name, "doctor")}
            </span>
          </li>
        ))}
      </ul>
    </Group>
  )
}
