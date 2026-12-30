import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Input } from "@/components/ui/input"

import { homeQueries, useChange, useUploadAdvanceWish } from "../../api/home"
import type { DialogTask } from "../../types"
import { Labelled } from "../labelled"
import { RequiredNote } from "../required-note"
import { Exercise } from "./draft-decision"
import { DecisionFooter, FormError, Loaded, TextField } from "./parts"

type Consent = Extract<DialogTask, { kind: "clinic_consent" }>["item"]

export function ClinicConsentForm({
  consent,
  onDone,
}: {
  consent: Consent
  onDone: () => void
}) {
  const id = useId()
  const detail = useQuery(
    homeQueries.roadmapVersion(consent.roadmap_version_id)
  )
  const [reason, setReason] = useState("")
  const [wish, setWish] = useState<File | null>(null)
  const hasSeenExercises = Boolean(detail.data)
  const upload = useUploadAdvanceWish()
  const decide = useChange({ success: "Đã lưu quyết định của bạn.", onDone })

  const send = (decision: "agreed" | "refused", wishFileId?: string) =>
    decide.mutate({
      method: "PUT",
      path: `/api/roadmap-versions/${consent.roadmap_version_id}/clinic-consent`,
      body: {
        decision,
        reason: reason.trim(),
        advance_wish_file_id: wishFileId,
      },
    })

  return (
    <>
      <p className="text-muted-foreground">
        Người bệnh chưa có ai quyết định thay, nên cần bạn quyết định.{" "}
        <Link
          to="/patients/$patientId"
          params={{ patientId: consent.patient.id }}
          className="text-foreground underline"
        >
          Xem hồ sơ
        </Link>{" "}
        trước khi quyết.
      </p>
      <Loaded query={detail}>
        {({ version }) => (
          <ul className="divide-y border-y">
            {version.items.map((item) => (
              <Exercise key={item.id} item={item} change={null} />
            ))}
          </ul>
        )}
      </Loaded>
      <TextField label="Lý do" required value={reason} onChange={setReason} />
      <Labelled
        label="Nguyện vọng đã ghi trước của người bệnh (nếu có)"
        htmlFor={`${id}-wish`}
        hint="PDF, JPEG hoặc PNG, tối đa 10 MB."
      >
        <Input
          id={`${id}-wish`}
          type="file"
          accept="application/pdf,image/jpeg,image/png"
          onChange={(event) => setWish(event.target.files?.[0] ?? null)}
        />
      </Labelled>
      <FormError error={upload.error ?? decide.error} />
      <RequiredNote />
      <DecisionFooter
        accept="Đồng ý"
        reason={reason}
        isPending={upload.isPending || decide.isPending}
        cannotAccept={!reason.trim() || !hasSeenExercises}
        onDecide={(isAgreed) => {
          const decision = isAgreed ? "agreed" : "refused"
          if (!wish) return send(decision)
          upload.mutate(wish, {
            onSuccess: (fileId) => send(decision, fileId),
          })
        }}
      />
    </>
  )
}
