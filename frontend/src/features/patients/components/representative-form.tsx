import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  FormError,
  GroupNote,
  Labelled,
  Loaded,
  ageOf,
  clinicToday,
  useChange,
} from "@/features/home"
import { openFile } from "@/lib/open-file"

import { patientQueries, useUploadPapers } from "../api/patients"
import type {
  PaperKind,
  Patient,
  Representative,
  RepresentativeKind,
} from "../api/patients"
import {
  paperLabels,
  papersFor,
  representativeKindLabels,
} from "../representative-labels"

export function RepresentativeForm({
  patient,
  onDone,
}: {
  patient: Patient
  onDone: () => void
}) {
  const representatives = useQuery(patientQueries.representatives(patient.id))
  return (
    <Loaded query={representatives}>
      {(list) => (
        <Fields
          patient={patient}
          current={list.find((it) => it.ended_at === null)}
          onDone={onDone}
        />
      )}
    </Loaded>
  )
}

function Fields({
  patient,
  current,
  onDone,
}: {
  patient: Patient
  current?: Representative
  onDone: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const isChild =
    patient.date_of_birth !== null && ageOf(patient.date_of_birth) < 18
  const papers = papersFor(isChild)
  const kinds = Object.keys(papers) as Array<RepresentativeKind>
  const [kind, setKind] = useState<RepresentativeKind>(
    isChild ? "legal" : "family_chosen"
  )
  const accepted = papers[kind] ?? []
  const [chosenPaper, setChosenPaper] = useState<PaperKind | null>(null)
  const paper =
    chosenPaper && accepted.includes(chosenPaper) ? chosenPaper : accepted[0]
  const [text, setText] = useState({
    full_name: "",
    date_of_birth: "",
    phone: "",
    relationship: "",
    organization_name: "",
    account_email: "",
  })
  const [paperFile, setPaperFile] = useState<File | null>(null)
  const [identityFile, setIdentityFile] = useState<File | null>(null)
  const [isCapable, setIsCapable] = useState(false)
  const [hasConfirmed, setHasConfirmed] = useState(false)
  const [stopReason, setStopReason] = useState<string | null>(null)

  const upload = useUploadPapers()
  const save = useChange({ success: "Đã lưu người đại diện.", onDone })
  const stop = useChange({ success: "Đã kết thúc vai trò.", onDone })
  const isPending = upload.isPending || save.isPending || stop.isPending

  const field = (name: keyof typeof text) => ({
    id: `${id}-${name}`,
    value: text[name],
    onChange: (event: { target: { value: string } }) =>
      setText({ ...text, [name]: event.target.value }),
  })
  const file = (name: string, onPick: (file: File | null) => void) => ({
    id: `${id}-${name}`,
    type: "file",
    accept: "application/pdf,image/jpeg,image/png",
    onChange: (event: { target: { files: FileList | null } }) =>
      onPick(event.target.files?.[0] ?? null),
  })

  if (current && stopReason !== null) {
    return (
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          stop.mutate({
            method: "PUT",
            path: `/api/representatives/${current.id}/ending`,
            body: { reason: stopReason.trim() },
          })
        }}
      >
        <Labelled
          label={`Lý do kết thúc vai trò của ${current.full_name}`}
          htmlFor={`${id}-stop`}
        >
          <Input
            id={`${id}-stop`}
            value={stopReason}
            onChange={(event) => setStopReason(event.target.value)}
            required
            maxLength={1000}
          />
        </Labelled>
        <FormError error={stop.error} />
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => setStopReason(null)}
          >
            Quay lại
          </Button>
          <Button type="submit" disabled={isPending || !stopReason.trim()}>
            Kết thúc vai trò
          </Button>
        </DialogFooter>
      </form>
    )
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (!paperFile || !identityFile) return
        upload.mutate(
          { paperFile, identityFile },
          {
            onSuccess: (files) =>
              save.mutate({
                method: "POST",
                path: `/api/patients/${patient.id}/representatives`,
                body: {
                  ...files,
                  client_key: clientKey,
                  replaces_id: current?.id ?? null,
                  kind,
                  paper_kind: paper,
                  full_name: text.full_name,
                  date_of_birth: text.date_of_birth,
                  phone: text.phone || null,
                  relationship: text.relationship || null,
                  organization_name:
                    kind === "organization" ? text.organization_name : null,
                  account_email: text.account_email || null,
                  is_fully_capable: isCapable,
                  has_confirmed: hasConfirmed,
                },
              }),
          }
        )
      }}
    >
      {current && (
        <GroupNote
          action={
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setStopReason("")}
            >
              Kết thúc vai trò
            </Button>
          }
        >
          {current.full_name} vẫn là người đại diện cho đến khi lưu xong người
          mới.
        </GroupNote>
      )}
      {current?.has_papers && (
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
              void openFile(`/api/representatives/${current.id}/paper`)
            }
          >
            Xem giấy tờ chứng minh
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
              void openFile(`/api/representatives/${current.id}/identity`)
            }
          >
            Xem giấy tờ tùy thân
          </Button>
        </div>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <Labelled label="Loại đại diện" htmlFor={`${id}-kind`}>
          <NativeSelect
            id={`${id}-kind`}
            className="w-full"
            value={kind}
            onChange={(event) =>
              setKind(event.target.value as RepresentativeKind)
            }
          >
            {kinds.map((it) => (
              <NativeSelectOption key={it} value={it}>
                {representativeKindLabels[it]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
        <Labelled label="Giấy tờ chứng minh" htmlFor={`${id}-paper`}>
          <NativeSelect
            id={`${id}-paper`}
            className="w-full"
            value={paper}
            onChange={(event) =>
              setChosenPaper(event.target.value as PaperKind)
            }
          >
            {accepted.map((it) => (
              <NativeSelectOption key={it} value={it}>
                {paperLabels[it]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
        <Labelled label="Họ tên người đại diện" htmlFor={`${id}-full_name`}>
          <Input {...field("full_name")} required maxLength={200} />
        </Labelled>
        <Labelled label="Ngày sinh" htmlFor={`${id}-date_of_birth`}>
          <Input
            {...field("date_of_birth")}
            type="date"
            required
            min="1900-01-01"
            max={clinicToday()}
          />
        </Labelled>
        <Labelled
          label={
            kind === "family_chosen"
              ? "Quan hệ với người bệnh"
              : "Quan hệ với người bệnh (không bắt buộc)"
          }
          htmlFor={`${id}-relationship`}
        >
          <Input
            {...field("relationship")}
            required={kind === "family_chosen"}
            maxLength={100}
          />
        </Labelled>
        <Labelled
          label="Số điện thoại (không bắt buộc)"
          htmlFor={`${id}-phone`}
        >
          <Input {...field("phone")} type="tel" maxLength={20} />
        </Labelled>
        {kind === "organization" && (
          <Labelled label="Tên tổ chức" htmlFor={`${id}-organization_name`}>
            <Input {...field("organization_name")} required maxLength={200} />
          </Labelled>
        )}
        <Labelled
          label="Email tài khoản (không bắt buộc)"
          htmlFor={`${id}-account_email`}
        >
          <Input {...field("account_email")} type="email" maxLength={255} />
        </Labelled>
        <Labelled label="Ảnh giấy tờ chứng minh" htmlFor={`${id}-paperFile`}>
          <Input {...file("paperFile", setPaperFile)} />
        </Labelled>
        <Labelled
          label="Ảnh giấy tờ tùy thân của người đại diện"
          htmlFor={`${id}-identityFile`}
        >
          <Input {...file("identityFile", setIdentityFile)} />
        </Labelled>
      </div>
      <label className="flex cursor-pointer items-center gap-3 px-1 text-sm">
        <Checkbox checked={isCapable} onCheckedChange={setIsCapable} />
        Đủ năng lực hành vi dân sự
      </label>
      <label className="flex cursor-pointer items-center gap-3 px-1 text-sm">
        <Checkbox checked={hasConfirmed} onCheckedChange={setHasConfirmed} />
        Đã xác nhận đồng ý làm người đại diện
      </label>
      <FormError error={upload.error ?? save.error} />
      <DialogFooter>
        <Button
          type="submit"
          disabled={
            isPending ||
            !paperFile ||
            !identityFile ||
            !isCapable ||
            !hasConfirmed
          }
        >
          Lưu người đại diện
        </Button>
      </DialogFooter>
    </form>
  )
}
