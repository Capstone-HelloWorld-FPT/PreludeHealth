import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { useCurrentUser } from "@/features/auth"

import { homeQueries, useChange } from "../../api/home"
import type { DoctorChange } from "../../types"
import { DecisionFooter, Fact, FormError, Loaded, TextField } from "./parts"

export function HandoverForm({
  change,
  onDone,
}: {
  change: DoctorChange
  onDone?: () => void
}) {
  const [note, setNote] = useState("")
  const save = useChange({ success: "Đã lưu bàn giao.", onDone })

  return (
    <>
      <TextField
        label={`Nội dung ${change.to.full_name} cần biết`}
        hint="Chỉ có thể duyệt yêu cầu đổi bác sĩ sau khi viết bàn giao."
        value={note}
        onChange={setNote}
      />
      <FormError error={save.error} />
      <DialogFooter>
        <Button
          disabled={save.isPending || !note.trim()}
          onClick={() =>
            save.mutate({
              method: "PUT",
              path: `/api/assignment-requests/${change.id}/handover`,
              body: { handover_note: note.trim() },
            })
          }
        >
          Lưu bàn giao
        </Button>
      </DialogFooter>
    </>
  )
}

export function ChangeDecision({
  change,
  onDone,
}: {
  change: DoctorChange
  onDone: () => void
}) {
  const { data: user } = useCurrentUser()
  const detail = useQuery(homeQueries.doctorChange(change.id))
  const [reason, setReason] = useState("")
  const decide = useChange({ success: "Đã lưu quyết định của bạn.", onDone })
  const isInvolved = [change.from, change.to, change.requested_by].some(
    (person) => person.id === user?.id
  )

  return (
    <>
      <dl className="space-y-3">
        <Fact label="Thay đổi">
          {change.from.full_name} → {change.to.full_name}
        </Fact>
        <Fact label={`Lý do ${change.requested_by.full_name} đề nghị`}>
          {change.reason}
        </Fact>
      </dl>
      <Loaded query={detail}>
        {({ handover_note, has_from_left }) =>
          handover_note ? (
            <dl>
              <Fact label="Bàn giao">{handover_note}</Fact>
            </dl>
          ) : has_from_left ? (
            <HandoverForm change={change} />
          ) : (
            <p className="text-muted-foreground">
              {change.from.full_name} chưa viết bàn giao nên chưa thể duyệt yêu
              cầu này.
            </p>
          )
        }
      </Loaded>
      <TextField
        label="Lý do quyết định"
        hint={
          isInvolved
            ? "Bắt buộc vì bạn có liên quan đến yêu cầu này. Bạn chỉ có thể quyết định khi không có người khác đủ quyền."
            : "Bắt buộc khi từ chối."
        }
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Duyệt"
        reason={reason}
        isPending={decide.isPending}
        cannotAccept={
          !detail.data?.handover_note || (isInvolved && !reason.trim())
        }
        onDecide={(approved) =>
          decide.mutate({
            method: "PUT",
            path: `/api/assignment-requests/${change.id}/decision`,
            body: { approved, reason: reason.trim() || undefined },
          })
        }
      />
    </>
  )
}
