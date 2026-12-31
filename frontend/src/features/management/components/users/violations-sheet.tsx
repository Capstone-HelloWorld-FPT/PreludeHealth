import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { Textarea } from "@/components/ui/textarea"
import { Fact, FormError, Labelled } from "@/features/home"

import {
  managementQueries,
  recordViolation,
  unlockAccount,
} from "../../api/management"
import type { Violation } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { formatDateTime } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { SheetBody, SheetSection } from "../shared/section"
import type { ManagedUser } from "../../types"

const categoryLabels: Record<Violation["category"], string> = {
  terms: "Vi phạm điều khoản sử dụng",
  unshared_data: "Cố xem dữ liệu chưa được chia sẻ",
  others_account: "Dùng tài khoản của người khác",
}

const groundLabels: Record<NonNullable<Violation["unlock_ground"]>, string> = {
  complaint_upheld: "Khiếu nại đúng, việc khóa là nhầm",
  promised: "Chủ tài khoản cam kết không lặp lại",
}

/** What a patient, representative or relative did against the terms, and the lock that came of it. */
export function ViolationsSheet({
  user,
  open,
  onOpenChange,
}: {
  user: ManagedUser
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const query = useQuery({
    ...managementQueries.violations(user.id),
    enabled: open,
  })

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 data-[side=right]:sm:max-w-xl">
        <SheetHeader className="border-b">
          <SheetTitle>Vi phạm điều khoản</SheetTitle>
          <SheetDescription className="truncate">
            {user.full_name}, {user.email}
          </SheetDescription>
        </SheetHeader>
        <SheetBody>
          {query.isPending ? (
            <TableSkeleton rows={3} />
          ) : query.isError ? (
            <QueryError
              error={query.error}
              forbidden="Tài khoản của bạn không có quyền xem các vi phạm."
              fallback="Không thể tải các vi phạm."
            />
          ) : (
            <Violations userId={user.id} violations={query.data} />
          )}
        </SheetBody>
      </SheetContent>
    </Sheet>
  )
}

function Violations({
  userId,
  violations,
}: {
  userId: number
  violations: Array<Violation>
}) {
  const current = violations.find(
    (it) => it.outcome === "locked" && !it.unlocked_at
  )
  return (
    <>
      {current ? (
        <SheetSection
          title="Tài khoản đang bị khóa"
          description="Người này không đăng nhập được, nhưng vẫn được khám và tập. Họ gửi khiếu nại tại quầy hoặc qua điện thoại."
        >
          {!current.is_emailed && (
            <Alert>
              <AlertTitle>Chưa báo được qua email</AlertTitle>
              <AlertDescription>
                Hãy gửi giấy báo ghi lý do khóa và cách khiếu nại cho người này.
              </AlertDescription>
            </Alert>
          )}
          <UnlockForm userId={userId} violation={current} />
        </SheetSection>
      ) : (
        <SheetSection
          title="Ghi nhận vi phạm"
          description="Vi phạm lần đầu thì nhắc, vi phạm lại thì khóa. Cố xem dữ liệu chưa được chia sẻ hoặc dùng tài khoản của người khác thì khóa ngay."
        >
          <RecordForm
            userId={userId}
            wasWarned={violations.some(
              (it) => it.unlock_ground !== "complaint_upheld"
            )}
          />
        </SheetSection>
      )}
      <SheetSection title="Các lần đã ghi nhận">
        {violations.length === 0 ? (
          <p className="text-sm text-muted-foreground">Chưa có vi phạm nào.</p>
        ) : (
          <ul className="divide-y rounded-xl border">
            {violations.map((it) => (
              <li key={it.id} className="space-y-3 p-3 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <p className="font-medium">{categoryLabels[it.category]}</p>
                  <Badge variant="secondary">
                    {it.outcome === "warned"
                      ? "Đã nhắc"
                      : it.unlocked_at
                        ? "Đã mở lại"
                        : "Đang khóa"}
                  </Badge>
                </div>
                <dl className="grid gap-3">
                  <Fact label="Ghi nhận lúc">
                    {formatDateTime(new Date(it.created_at))}
                  </Fact>
                  <Fact label="Lý do">{it.reason}</Fact>
                  <Fact label="Bằng chứng">{it.evidence}</Fact>
                  {it.unlocked_at && it.unlock_ground && (
                    <Fact
                      label={`Mở lại lúc ${formatDateTime(new Date(it.unlocked_at))}`}
                    >
                      {groundLabels[it.unlock_ground]}: {it.unlock_note}
                    </Fact>
                  )}
                </dl>
              </li>
            ))}
          </ul>
        )}
      </SheetSection>
    </>
  )
}

function RecordForm({
  userId,
  wasWarned,
}: {
  userId: number
  wasWarned: boolean
}) {
  const id = useId()
  const [clientKey, setClientKey] = useState(() => crypto.randomUUID())
  const [category, setCategory] = useState<Violation["category"]>("terms")
  const [reason, setReason] = useState("")
  const [evidence, setEvidence] = useState("")
  const locks = wasWarned || category !== "terms"
  const record = useManagementMutation({
    mutationFn: () =>
      recordViolation(userId, {
        client_key: clientKey,
        category,
        reason,
        evidence,
      }),
    success: locks ? "Đã khóa tài khoản" : "Đã gửi lời nhắc",
  })

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        record.mutate(undefined, {
          onSuccess: () => {
            setClientKey(crypto.randomUUID())
            setCategory("terms")
            setReason("")
            setEvidence("")
          },
        })
      }}
    >
      <Labelled label="Loại vi phạm" htmlFor={`${id}-category`}>
        <NativeSelect
          id={`${id}-category`}
          className="w-full"
          value={category}
          onChange={(event) =>
            setCategory(event.target.value as Violation["category"])
          }
        >
          {Object.entries(categoryLabels).map(([value, label]) => (
            <NativeSelectOption key={value} value={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </Labelled>
      <Labelled label="Lý do" htmlFor={`${id}-reason`}>
        <Textarea
          id={`${id}-reason`}
          required
          maxLength={1000}
          aria-describedby={`${id}-reason-note`}
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        />
        <p
          id={`${id}-reason-note`}
          className="px-1 text-xs text-muted-foreground"
        >
          Chủ tài khoản đọc được phần này{locks ? ", qua email" : ""}. Không ghi
          thông tin sức khỏe.
        </p>
      </Labelled>
      <Labelled label="Bằng chứng" htmlFor={`${id}-evidence`}>
        <Textarea
          id={`${id}-evidence`}
          required
          maxLength={5000}
          aria-describedby={`${id}-evidence-note`}
          value={evidence}
          onChange={(event) => setEvidence(event.target.value)}
        />
        <p
          id={`${id}-evidence-note`}
          className="px-1 text-xs text-muted-foreground"
        >
          Chỉ phòng khám đọc được: đã thấy gì, khi nào, ai báo.
        </p>
      </Labelled>
      <FormError error={record.error} />
      <Button
        type="submit"
        variant={locks ? "destructive" : "default"}
        disabled={record.isPending}
      >
        {locks ? "Ghi nhận và khóa tài khoản" : "Ghi nhận và nhắc"}
      </Button>
    </form>
  )
}

function UnlockForm({
  userId,
  violation,
}: {
  userId: number
  violation: Violation
}) {
  const id = useId()
  const [ground, setGround] = useState("")
  const [note, setNote] = useState("")
  const unlock = useManagementMutation({
    mutationFn: () => unlockAccount(userId, violation.id, { ground, note }),
    success: "Đã mở lại tài khoản",
  })

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        unlock.mutate(undefined)
      }}
    >
      <Labelled label="Căn cứ mở lại" htmlFor={`${id}-ground`}>
        <NativeSelect
          id={`${id}-ground`}
          className="w-full"
          required
          value={ground}
          onChange={(event) => setGround(event.target.value)}
        >
          <NativeSelectOption value="">Chọn một căn cứ…</NativeSelectOption>
          {Object.entries(groundLabels).map(([value, label]) => (
            <NativeSelectOption key={value} value={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </Labelled>
      <Labelled label="Ghi chú" htmlFor={`${id}-note`}>
        <Textarea
          id={`${id}-note`}
          required
          maxLength={1000}
          value={note}
          onChange={(event) => setNote(event.target.value)}
        />
      </Labelled>
      <FormError error={unlock.error} />
      <Button type="submit" disabled={unlock.isPending}>
        Mở lại tài khoản
      </Button>
    </form>
  )
}
