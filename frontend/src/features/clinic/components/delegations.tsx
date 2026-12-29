import { useId, useState } from "react"
import { useMutation, useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"
import { toast } from "sonner"

import { EmptyState } from "@/components/empty-state"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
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
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  clinicToday,
  errorMessage,
  formatBirthDate as formatDate,
  useChange,
} from "@/features/home"

import {
  delegationQueries,
  uploadDelegationFile,
  useOpenFile,
} from "../api/delegations"
import type { Delegation, DelegationOptions } from "../api/delegations"

/** Who stands in for an absent department head, now, later and before. */
export function Delegations({ accountId }: { accountId: number }) {
  const delegations = useQuery(delegationQueries.list())
  const options = useQuery(delegationQueries.options())
  const [isAdding, setIsAdding] = useState(false)
  const [ending, setEnding] = useState<Delegation | null>(null)
  const lendable = options.data?.roles ?? []

  return (
    <Group
      title="Ủy quyền trưởng khoa"
      actions={
        lendable.length > 0 && (
          <Button size="sm" variant="ghost" onClick={() => setIsAdding(true)}>
            <PlusIcon aria-hidden />
            Tạo ủy quyền
          </Button>
        )
      }
    >
      <GroupNote>
        Người thay có mọi quyền của vai trò được ủy quyền trong những ngày đã
        chọn. Quyền tự hết khi qua ngày cuối.
      </GroupNote>
      <FormError error={options.error} />
      <Loaded query={delegations}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState title="Chưa có ủy quyền nào." />
          ) : (
            <ul className="divide-y">
              {list.map((delegation) => (
                <DelegationRow
                  key={delegation.id}
                  delegation={delegation}
                  canEnd={lendable.some(
                    ({ role }) => role.id === delegation.role.id
                  )}
                  onEnd={() => setEnding(delegation)}
                />
              ))}
            </ul>
          )
        }
      </Loaded>
      {isAdding && options.data && (
        <CreateDialog
          options={options.data}
          accountId={accountId}
          onClose={() => setIsAdding(false)}
        />
      )}
      {ending && (
        <EndDialog delegation={ending} onClose={() => setEnding(null)} />
      )}
    </Group>
  )
}

/** Days as YYYY-MM-DD compare in order. */
function stateOf({ revoked_at, starts_on, ends_on }: Delegation) {
  const today = clinicToday()
  if (revoked_at) return "revoked"
  if (ends_on < today) return "ended"
  return starts_on > today ? "upcoming" : "running"
}

const stateLabels = {
  running: "Đang hiệu lực",
  upcoming: "Sắp tới",
  ended: "Đã hết hạn",
  revoked: "Đã thu hồi",
}

function DelegationRow({
  delegation,
  canEnd,
  onEnd,
}: {
  delegation: Delegation
  canEnd: boolean
  onEnd: () => void
}) {
  const { id, from, to, role, starts_on, ends_on, has_approval } = delegation
  const state = stateOf(delegation)
  const file = useOpenFile()
  const openFile = (name: string) =>
    file.mutate(`/api/head-delegations/${id}/${name}`, {
      onError: (error) => toast.error(errorMessage(error)),
    })

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-3 py-2.5 text-sm">
      <div className="min-w-0 flex-1 basis-60">
        <p className="font-medium">
          {to.full_name} thay {from.full_name}
        </p>
        <p className="text-muted-foreground tabular-nums">
          {role.label} · {formatDate(starts_on)} – {formatDate(ends_on)}
        </p>
      </div>
      <span
        className={state === "running" ? "text-cite" : "text-muted-foreground"}
      >
        {stateLabels[state]}
      </span>
      <div className="flex flex-wrap gap-1">
        {canEnd && (state === "running" || state === "upcoming") && (
          <Button size="sm" variant="outline" onClick={onEnd}>
            {state === "running" ? "Thu hồi" : "Hủy"}
          </Button>
        )}
        <Button
          size="sm"
          variant="ghost"
          disabled={file.isPending}
          onClick={() => openFile("document")}
        >
          Văn bản
        </Button>
        {has_approval && (
          <Button
            size="sm"
            variant="ghost"
            disabled={file.isPending}
            onClick={() => openFile("approval")}
          >
            Chấp thuận
          </Button>
        )}
      </div>
    </li>
  )
}

function EndDialog({
  delegation,
  onClose,
}: {
  delegation: Delegation
  onClose: () => void
}) {
  const isRunning = stateOf(delegation) === "running"
  const end = useChange({
    success: isRunning ? "Đã thu hồi ủy quyền." : "Đã hủy ủy quyền.",
    onDone: onClose,
  })
  return (
    <AlertDialog
      open
      onOpenChange={(isOpen) => !isOpen && !end.isPending && onClose()}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {isRunning ? "Thu hồi ủy quyền này?" : "Hủy ủy quyền này?"}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {isRunning
              ? `${delegation.to.full_name} mất ngay các quyền của vai trò ${delegation.role.label} được ủy quyền.`
              : `${delegation.to.full_name} sẽ không thay ${delegation.from.full_name} nữa.`}{" "}
            Muốn ủy quyền lại thì phải tạo mới.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <FormError error={end.error} />
        <AlertDialogFooter>
          <AlertDialogCancel disabled={end.isPending}>
            Giữ ủy quyền
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={end.isPending}
            onClick={() =>
              end.mutate({
                method: "DELETE",
                path: `/api/head-delegations/${delegation.id}`,
              })
            }
          >
            {isRunning ? "Thu hồi" : "Hủy ủy quyền"}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function CreateDialog({
  options: { roles, doctors },
  accountId,
  onClose,
}: {
  options: DelegationOptions
  accountId: number
  onClose: () => void
}) {
  const id = useId()
  const today = clinicToday()
  // Most heads lend their own role.
  const [picked, setPicked] = useState(() =>
    String(
      Math.max(
        0,
        roles.findIndex((it) => it.account.id === accountId)
      )
    )
  )
  const [doctor, setDoctor] = useState("")
  const [from, setFrom] = useState(today)
  const [until, setUntil] = useState("")
  const [document, setDocument] = useState<File | null>(null)
  const [approval, setApproval] = useState<File | null>(null)
  const upload = useMutation({
    mutationFn: async (signed: File) => ({
      document_file_id: await uploadDelegationFile(signed),
      approval_file_id: approval
        ? await uploadDelegationFile(approval)
        : undefined,
    }),
  })
  const save = useChange({ success: "Đã tạo ủy quyền.", onDone: onClose })

  const lent = roles.at(Number(picked))
  const able = doctors.filter(
    (it) =>
      it.id !== lent?.account.id &&
      it.from <= from &&
      (!it.until || it.until >= (until || from))
  )
  // Other days can rule out the doctor chosen before.
  const standIn = able.find((it) => String(it.id) === doctor)
  const isPending = upload.isPending || save.isPending

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && !isPending && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Tạo ủy quyền</DialogTitle>
          <DialogDescription>
            Tự có hiệu lực từ đầu ngày bắt đầu đến hết ngày cuối.
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            if (!lent || !standIn || !document || isPending) return
            save.reset()
            upload.mutate(document, {
              onSuccess: (files) =>
                save.mutate({
                  method: "POST",
                  path: "/api/head-delegations",
                  body: {
                    from_account_id: lent.account.id,
                    to_account_id: standIn.id,
                    role_id: lent.role.id,
                    starts_on: from,
                    ends_on: until,
                    ...files,
                  },
                }),
            })
          }}
        >
          <Labelled label="Người vắng và vai trò" htmlFor={`${id}-role`}>
            <NativeSelect
              id={`${id}-role`}
              className="w-full"
              value={picked}
              onChange={(event) => setPicked(event.target.value)}
            >
              {roles.map(({ account, role }, index) => (
                <NativeSelectOption
                  key={`${account.id}-${role.id}`}
                  value={index}
                >
                  {account.full_name} · {role.label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          <div className="grid gap-4 sm:grid-cols-2">
            <Labelled label="Từ ngày" htmlFor={`${id}-from`}>
              <Input
                id={`${id}-from`}
                type="date"
                required
                value={from}
                onChange={(event) => setFrom(event.target.value)}
              />
            </Labelled>
            <Labelled label="Đến hết ngày" htmlFor={`${id}-until`}>
              <Input
                id={`${id}-until`}
                type="date"
                required
                min={from > today ? from : today}
                value={until}
                onChange={(event) => setUntil(event.target.value)}
              />
            </Labelled>
          </div>
          <Labelled
            label="Người thay"
            htmlFor={`${id}-doctor`}
            hint={
              able.length === 0
                ? "Không có bác sĩ nào đủ điều kiện. Cần nhập ngày hành nghề và hạn chứng chỉ của bác sĩ ở trang Người dùng."
                : "Bác sĩ hành nghề từ 36 tháng, chứng chỉ còn hạn đến hết ngày cuối."
            }
          >
            <NativeSelect
              id={`${id}-doctor`}
              className="w-full"
              required
              value={standIn ? doctor : ""}
              onChange={(event) => setDoctor(event.target.value)}
            >
              <NativeSelectOption value="">Chọn…</NativeSelectOption>
              {able.map((it) => (
                <NativeSelectOption key={it.id} value={it.id}>
                  {it.full_name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          <FileField
            label="Văn bản ủy quyền đã ký"
            hint="PDF, JPEG hoặc PNG, tối đa 10 MB."
            onChange={setDocument}
          />
          <FileField
            label="Văn bản chấp thuận (khi vắng từ 90 ngày)"
            hint="Của cơ quan cấp giấy phép. Các đợt ủy quyền liền nhau được tính chung."
            onChange={setApproval}
          />
          <FormError error={upload.error ?? save.error} />
          <DialogFooter>
            <Button
              type="submit"
              disabled={isPending || !standIn || !document || !until}
            >
              {isPending ? "Đang lưu…" : "Tạo ủy quyền"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function FileField({
  label,
  hint,
  onChange,
}: {
  label: string
  hint: string
  onChange: (file: File | null) => void
}) {
  const id = useId()
  return (
    <Labelled label={label} htmlFor={id} hint={hint}>
      <Input
        id={id}
        type="file"
        accept="application/pdf,image/jpeg,image/png"
        onChange={(event) => onChange(event.target.files?.[0] ?? null)}
      />
    </Labelled>
  )
}
