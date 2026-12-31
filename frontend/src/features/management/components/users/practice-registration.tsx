import { useId, useState } from "react"
import type { FormEvent } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { PlusIcon, XIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import { Textarea } from "@/components/ui/textarea"
import {
  clinicToday,
  dayOf,
  Fact,
  FormError,
  formatBirthDate,
  homeKeys,
  Labelled,
} from "@/features/home"

import {
  completePractice,
  managementQueries,
  registerPractice,
} from "../../api/management"
import type {
  PracticeDetails,
  PracticeRegistration,
} from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { QueryError } from "../shared/query-state"
import { SheetSection } from "../shared/section"
import { groupHours, ungroupHours, weekdayLabels } from "./practice-hours"
import type { HoursGroup } from "./practice-hours"

const employmentLabels: Record<PracticeDetails["employment"], string> = {
  permanent: "Cơ hữu",
  collaborator: "Cộng tác",
}

/** What a doctor or therapist is registered to practise, and its versions. */
export function PracticeSection({ userId }: { userId: number }) {
  const query = useQuery(managementQueries.practiceRegistrations(userId))
  const [isEditing, setIsEditing] = useState(false)
  if (query.isPending) return null
  const newest = query.data?.at(0)
  const earlier = query.data?.slice(1) ?? []

  return (
    <SheetSection
      title="Đăng ký hành nghề"
      description="Chưa có bản nào hoàn tất, hoặc giấy phép đã hết hạn, thì không xếp được ca mới và không được phân công. Mỗi thay đổi là một phiên bản mới; trong lúc chờ hoàn tất, bản hoàn tất trước đó vẫn dùng được."
    >
      {query.isError ? (
        <QueryError
          error={query.error}
          forbidden="Tài khoản của bạn không có quyền xem đăng ký hành nghề."
          fallback="Không thể tải đăng ký hành nghề."
        />
      ) : isEditing ? (
        <PracticeForm
          userId={userId}
          current={newest}
          onDone={() => setIsEditing(false)}
        />
      ) : (
        <>
          {newest ? (
            <div className="space-y-3 rounded-xl border p-3">
              <Version registration={newest} />
              {!newest.completed_on && (
                <CompletionForm userId={userId} version={newest.version_no} />
              )}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">
              Chưa có đăng ký hành nghề.
            </p>
          )}
          <Button
            size="sm"
            variant="outline"
            onClick={() => setIsEditing(true)}
          >
            {newest ? "Thay đổi đăng ký" : "Nhập đăng ký"}
          </Button>
          {earlier.length > 0 && (
            <details className="text-sm">
              <summary className="cursor-pointer text-muted-foreground">
                {earlier.length} phiên bản trước
              </summary>
              <ul className="mt-2 divide-y rounded-xl border">
                {earlier.map((registration) => (
                  <li key={registration.version_no} className="p-3">
                    <Version registration={registration} />
                  </li>
                ))}
              </ul>
            </details>
          )}
        </>
      )}
    </SheetSection>
  )
}

function Version({ registration: it }: { registration: PracticeRegistration }) {
  return (
    <div className="space-y-3 text-sm">
      <div className="flex flex-wrap items-center gap-2">
        <p className="font-medium">
          Phiên bản {it.version_no}, nhập{" "}
          {formatBirthDate(dayOf(it.created_at))}
        </p>
        <Badge variant={it.completed_on ? "secondary" : "outline"}>
          {it.completed_on
            ? `Hoàn tất ${formatBirthDate(it.completed_on)}`
            : "Chưa hoàn tất"}
        </Badge>
      </div>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Số giấy phép">{it.license_no}</Fact>
        <Fact label="Loại">{employmentLabels[it.employment]}</Fact>
        <Fact label="Hành nghề phục hồi chức năng từ">
          {it.practising_since
            ? formatBirthDate(it.practising_since)
            : "Chưa ghi"}
        </Fact>
        <Fact label="Giấy phép hết hạn">
          {it.license_expires_on
            ? formatBirthDate(it.license_expires_on)
            : "Không có hạn"}
        </Fact>
        <Fact label="Phạm vi hành nghề">{it.scope}</Fact>
        <Fact label="Nơi làm khác">{it.other_workplace ?? "Không có"}</Fact>
        <Fact label="Giờ hành nghề">
          {groupHours(it.hours)
            .map(
              (group) =>
                `${group.weekdays.map((day) => weekdayLabels[day]).join(", ")}: ${group.starts_at}-${group.ends_at}${group.place === "elsewhere" ? " (nơi khác)" : ""}`
            )
            .join("\n")}
        </Fact>
      </dl>
    </div>
  )
}

function CompletionForm({
  userId,
  version,
}: {
  userId: number
  version: number
}) {
  const id = useId()
  const [day, setDay] = useState(clinicToday())
  const queryClient = useQueryClient()
  const complete = useManagementMutation({
    mutationFn: async () => {
      await completePractice(userId, {
        version_no: version,
        completed_on: day,
      })
      // Who can have shifts and patients.
      void queryClient.invalidateQueries({ queryKey: homeKeys.all })
    },
    success: "Đã ghi hoàn tất đăng ký",
  })
  return (
    <form
      className="space-y-2 border-t pt-3"
      onSubmit={(event) => {
        event.preventDefault()
        complete.mutate(undefined)
      }}
    >
      <div className="flex flex-wrap items-end gap-2">
        <Labelled label="Ngày hoàn tất đăng ký" htmlFor={id}>
          <Input
            id={id}
            type="date"
            required
            max={clinicToday()}
            value={day}
            onChange={(event) => setDay(event.target.value)}
          />
        </Labelled>
        <Button type="submit" size="sm" disabled={complete.isPending}>
          Ghi hoàn tất
        </Button>
      </div>
      <FormError error={complete.error} />
    </form>
  )
}

const newGroup = (place: HoursGroup["place"]): HoursGroup => ({
  place,
  weekdays: [],
  starts_at: "",
  ends_at: "",
})

function PracticeForm({
  userId,
  current,
  onDone,
}: {
  userId: number
  current?: PracticeRegistration
  onDone: () => void
}) {
  const id = useId()
  const role = useQuery(managementQueries.clinicRole(userId)).data
  const [employment, setEmployment] = useState(
    current?.employment ?? "permanent"
  )
  const [licenseNo, setLicenseNo] = useState(current?.license_no ?? "")
  const [scope, setScope] = useState(current?.scope ?? "")
  // The first version starts from what the clinic already knows about a doctor.
  const [since, setSince] = useState((current ?? role)?.practising_since ?? "")
  const [expires, setExpires] = useState(
    (current ?? role)?.license_expires_on ?? ""
  )
  const [workplace, setWorkplace] = useState(current?.other_workplace ?? "")
  const [groups, setGroups] = useState(
    current ? groupHours(current.hours) : [newGroup("clinic")]
  )
  const queryClient = useQueryClient()
  const save = useManagementMutation({
    mutationFn: async (payload: PracticeDetails) => {
      await registerPractice(userId, payload)
      // Who can stand in for a department head.
      void queryClient.invalidateQueries({ queryKey: homeKeys.all })
      onDone()
    },
    success: "Đã lưu đăng ký hành nghề",
  })
  const change = (index: number, changes: Partial<HoursGroup>) =>
    setGroups(groups.map((it, i) => (i === index ? { ...it, ...changes } : it)))

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate({
      employment,
      license_no: licenseNo,
      scope,
      practising_since: since || null,
      license_expires_on: expires || null,
      other_workplace: workplace.trim() || null,
      hours: ungroupHours(groups),
    })
  }

  return (
    <form
      className="space-y-3 rounded-xl border bg-muted/30 p-3"
      onSubmit={submit}
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <Labelled label="Số giấy phép hành nghề" htmlFor={`${id}-license`}>
          <Input
            id={`${id}-license`}
            required
            maxLength={50}
            autoComplete="off"
            value={licenseNo}
            onChange={(event) => setLicenseNo(event.target.value)}
          />
        </Labelled>
        <Labelled label="Loại" htmlFor={`${id}-employment`}>
          <NativeSelect
            id={`${id}-employment`}
            className="w-full"
            value={employment}
            onChange={(event) =>
              setEmployment(event.target.value as typeof employment)
            }
          >
            {Object.entries(employmentLabels).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
        <Labelled
          label="Hành nghề phục hồi chức năng từ (nếu có)"
          htmlFor={`${id}-since`}
        >
          <Input
            id={`${id}-since`}
            type="date"
            max={clinicToday()}
            value={since}
            onChange={(event) => setSince(event.target.value)}
          />
        </Labelled>
        <Labelled label="Giấy phép hết hạn (nếu có)" htmlFor={`${id}-expires`}>
          <Input
            id={`${id}-expires`}
            type="date"
            value={expires}
            onChange={(event) => setExpires(event.target.value)}
          />
        </Labelled>
      </div>
      <Labelled label="Phạm vi hành nghề" htmlFor={`${id}-scope`}>
        <Textarea
          id={`${id}-scope`}
          required
          maxLength={2000}
          value={scope}
          onChange={(event) => setScope(event.target.value)}
        />
      </Labelled>
      <Labelled label="Nơi làm khác (nếu có)" htmlFor={`${id}-workplace`}>
        <Input
          id={`${id}-workplace`}
          maxLength={500}
          autoComplete="off"
          value={workplace}
          onChange={(event) => setWorkplace(event.target.value)}
        />
      </Labelled>

      <p className="px-1 text-xs text-muted-foreground">
        Giờ hành nghề mỗi tuần, gồm cả giờ ở nơi khác
      </p>
      {groups.map((group, index) => (
        <fieldset
          key={index}
          aria-label={`Giờ hành nghề ${index + 1}`}
          className="space-y-2 rounded-xl border bg-background p-3"
        >
          <div className="flex flex-wrap items-center gap-2">
            <NativeSelect
              aria-label="Nơi làm"
              value={group.place}
              onChange={(event) =>
                change(index, {
                  place: event.target.value as HoursGroup["place"],
                })
              }
            >
              <NativeSelectOption value="clinic">Phòng khám</NativeSelectOption>
              <NativeSelectOption value="elsewhere">
                Nơi khác
              </NativeSelectOption>
            </NativeSelect>
            <Input
              type="time"
              required
              aria-label="Từ giờ"
              className="w-28"
              value={group.starts_at}
              onChange={(event) =>
                change(index, { starts_at: event.target.value })
              }
            />
            <Input
              type="time"
              required
              aria-label="Đến giờ"
              className="w-28"
              value={group.ends_at}
              onChange={(event) =>
                change(index, { ends_at: event.target.value })
              }
            />
            {groups.length > 1 && (
              <Button
                type="button"
                variant="action"
                size="icon-sm"
                aria-label={`Xóa giờ hành nghề ${index + 1}`}
                onClick={() => setGroups(groups.filter((_, i) => i !== index))}
              >
                <XIcon aria-hidden />
              </Button>
            )}
          </div>
          <div className="flex flex-wrap gap-x-4 gap-y-2 text-sm">
            {Object.entries(weekdayLabels).map(([value, label]) => {
              const day = Number(value)
              return (
                <label
                  key={day}
                  className="flex cursor-pointer items-center gap-2"
                >
                  <Checkbox
                    required={group.weekdays.length === 0}
                    checked={group.weekdays.includes(day)}
                    onCheckedChange={(isChecked) =>
                      change(index, {
                        weekdays: isChecked
                          ? [...group.weekdays, day]
                          : group.weekdays.filter((it) => it !== day),
                      })
                    }
                  />
                  {label}
                </label>
              )
            })}
          </div>
        </fieldset>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => setGroups([...groups, newGroup("clinic")])}
      >
        <PlusIcon aria-hidden />
        Thêm giờ
      </Button>

      <FormError error={save.error} />
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={save.isPending}>
          Lưu đăng ký
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onDone}>
          Hủy
        </Button>
      </div>
    </form>
  )
}
