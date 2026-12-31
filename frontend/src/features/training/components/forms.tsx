import { useId, useState } from "react"
import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  RequiredNote,
  Choice,
  FormError,
  Labelled,
  TextField,
  checkFields,
  skillLabels,
  useChange,
} from "@/features/home"

import { useUploadConsent } from "../api/training"

type Skill = keyof typeof skillLabels

export function FormDialog({
  title,
  description,
  submit,
  error,
  isDisabled,
  onSubmit,
  onClose,
  children,
}: {
  title: string
  description: string
  submit: string
  error: unknown
  isDisabled: boolean
  onSubmit: () => void
  onClose: () => void
  children?: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            if (checkFields(event.currentTarget.elements)) onSubmit()
          }}
        >
          {children}
          <FormError error={error} />
          <RequiredNote />
          <DialogFooter>
            <Button type="submit" disabled={isDisabled}>
              {submit}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** Pausing needs a reason, and so does keeping a roadmap after a change. */
export function ReasonDialog({
  title,
  description,
  submit,
  path,
  onClose,
}: {
  title: string
  description: string
  submit: string
  path: string
  onClose: () => void
}) {
  const [reason, setReason] = useState("")
  const save = useChange({ success: "Đã lưu.", onDone: onClose })
  return (
    <FormDialog
      title={title}
      description={description}
      submit={submit}
      error={save.error}
      isDisabled={save.isPending}
      onSubmit={() =>
        save.mutate({ method: "PUT", path, body: { reason: reason.trim() } })
      }
      onClose={onClose}
    >
      <TextField
        label="Lý do"
        required
        error="Hãy nhập lý do."
        value={reason}
        onChange={setReason}
      />
    </FormDialog>
  )
}

/** The main doctor explained the roadmap, and whoever decides signed a paper or reads back an emailed code. */
export function ConsentDialog({
  roadmapId,
  doctorId,
  onClose,
}: {
  roadmapId: string
  doctorId: number
  onClose: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [decision, setDecision] = useState<"agreed" | "refused">("agreed")
  const [method, setMethod] = useState<"paper" | "otp">("paper")
  const [file, setFile] = useState<File | null>(null)
  const [code, setCode] = useState("")
  const upload = useUploadConsent()
  const sendCode = useChange({ success: "Đã gửi mã." })
  const save = useChange({
    success: "Đã lưu quyết định.",
    onDone: onClose,
  })
  const record = (signature: object) =>
    save.mutate({
      method: "POST",
      path: `/api/roadmap-versions/${roadmapId}/treatment-consents`,
      body: {
        client_key: clientKey,
        explained_by_id: doctorId,
        decision,
        method,
        ...signature,
      },
    })
  const isByPaper = method === "paper"

  return (
    <FormDialog
      title="Đồng ý điều trị"
      description="Bác sĩ chính giải thích lộ trình trước, sau đó người quyết định ký giấy hoặc đọc lại mã gửi qua email."
      submit="Lưu"
      error={
        isByPaper
          ? (upload.error ?? save.error)
          : (sendCode.error ?? save.error)
      }
      isDisabled={upload.isPending || save.isPending}
      onSubmit={() => {
        if (!isByPaper) {
          sendCode.reset()
          record({ otp: code })
          return
        }
        if (!file) return
        upload.mutate(file, {
          onSuccess: (fileId) => record({ evidence_file_id: fileId }),
        })
      }}
      onClose={onClose}
    >
      <Choice
        label="Quyết định"
        options={{ agreed: "Đồng ý", refused: "Từ chối" }}
        value={decision}
        onChange={(next) => {
          setDecision(next)
          // A code only signs the decision it was sent for.
          setCode("")
        }}
      />
      <Choice
        label="Cách ký"
        options={{ paper: "Giấy đã ký", otp: "Mã qua email" }}
        value={method}
        onChange={setMethod}
      />
      {isByPaper ? (
        <Labelled
          label="Giấy đã ký"
          htmlFor={`${id}-file`}
          hint="PDF, JPEG hoặc PNG, tối đa 10 MB."
          error="Hãy chọn ảnh hoặc bản quét giấy đã ký."
        >
          <Input
            id={`${id}-file`}
            key="file"
            required
            type="file"
            accept="application/pdf,image/jpeg,image/png"
            onChange={(event) => setFile(event.target.files?.[0] ?? null)}
          />
        </Labelled>
      ) : (
        <Labelled
          label="Mã ký"
          htmlFor={`${id}-code`}
          hint="Mã gửi đến email của người quyết định và chỉ dùng cho quyết định đang chọn."
          error="Hãy nhập đủ 6 chữ số của mã."
        >
          <div className="flex gap-2">
            <Input
              id={`${id}-code`}
              required
              inputMode="numeric"
              autoComplete="off"
              pattern="[0-9]{6}"
              value={code}
              onChange={(event) => setCode(event.target.value.trim())}
            />
            <Button
              type="button"
              variant="outline"
              disabled={sendCode.isPending}
              onClick={() => {
                save.reset()
                sendCode.mutate({
                  method: "POST",
                  path: `/api/roadmap-versions/${roadmapId}/signing-codes`,
                  body: { decision },
                })
              }}
            >
              Gửi mã
            </Button>
          </div>
        </Labelled>
      )}
    </FormDialog>
  )
}

export function OrderDialog({
  episodeId,
  kind,
  hasRoadmap,
  onClose,
}: {
  episodeId: string
  kind: "therapy" | "assessment"
  hasRoadmap: boolean
  onClose: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const isTherapy = kind === "therapy"
  const [skill, setSkill] = useState<Skill>("physical")
  const [count, setCount] = useState("10")
  const save = useChange({ success: "Đã ra chỉ định.", onDone: onClose })

  return (
    <FormDialog
      title={isTherapy ? "Chỉ định tập" : "Chỉ định lượng giá"}
      description={
        isTherapy
          ? "Sau đó sẽ có người phân công kỹ thuật viên và đặt buổi tập."
          : hasRoadmap
            ? "Sau đó sẽ có người phân công kỹ thuật viên chấm điểm."
            : "Khi chưa có lộ trình được duyệt, kỹ thuật viên chỉ có thể lượng giá."
      }
      submit="Chỉ định"
      error={save.error}
      isDisabled={save.isPending}
      onSubmit={() =>
        save.mutate({
          method: "POST",
          path: `/api/episodes/${episodeId}/therapy-orders`,
          body: {
            client_key: clientKey,
            kind,
            skill,
            session_count: isTherapy ? Number(count) : undefined,
          },
        })
      }
      onClose={onClose}
    >
      <div className="grid grid-cols-2 gap-4">
        <Labelled label="Chuyên môn của kỹ thuật viên" htmlFor={`${id}-skill`}>
          <NativeSelect
            id={`${id}-skill`}
            className="w-full"
            value={skill}
            onChange={(event) => setSkill(event.target.value as Skill)}
          >
            {(Object.entries(skillLabels) as Array<[Skill, string]>).map(
              ([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              )
            )}
          </NativeSelect>
        </Labelled>
        {isTherapy && (
          <Labelled
            label="Số buổi tập"
            htmlFor={`${id}-count`}
            error="Hãy nhập số buổi từ 1 đến 100."
          >
            <Input
              id={`${id}-count`}
              type="number"
              required
              min={1}
              max={100}
              value={count}
              onChange={(event) => setCount(event.target.value)}
            />
          </Labelled>
        )}
      </div>
    </FormDialog>
  )
}
