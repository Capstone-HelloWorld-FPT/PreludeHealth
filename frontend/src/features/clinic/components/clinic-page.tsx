import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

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
  Fact,
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  WorkPage,
  formatMoment,
  useChange,
} from "@/features/home"

import { clinicQueries } from "../api/clinic"
import type { Exercise, Setting, SettingValue } from "../api/clinic"
import { Delegations } from "./delegations"

/** What the clinic decides itself: which exercises it uses, its numbers, and who stands in for the head. */
export function ClinicPage() {
  return (
    <WorkPage
      title="Phòng khám"
      needs={[
        "clinic.settings.manage",
        "clinic.clinical_settings.manage",
        "clinic.head_delegations.manage",
      ]}
    >
      {({ nodes }, user) => {
        const isClinical = nodes.includes("clinic.clinical_settings.manage")
        const isTechnical = nodes.includes("clinic.settings.manage")
        return (
          <>
            {nodes.includes("clinic.head_delegations.manage") && (
              <Delegations accountId={user.id} />
            )}
            {isClinical && <Exercises />}
            {(isClinical || isTechnical) && (
              <Settings
                kinds={[
                  ...(isClinical ? (["clinical"] as const) : []),
                  ...(isTechnical ? (["technical"] as const) : []),
                ]}
              />
            )}
          </>
        )
      }}
    </WorkPage>
  )
}

function Exercises() {
  const exercises = useQuery(clinicQueries.exercises())
  return (
    <Group
      title="Bài tập"
      count={exercises.data?.filter((it) => it.is_active).length}
    >
      <GroupNote>
        Bác sĩ chỉ có thể dùng những bài tập bạn đã duyệt. Kiểm tra quy tắc của
        từng bài trước khi duyệt.
      </GroupNote>
      <Loaded query={exercises}>
        {(list) => (
          <>
            {list.map((exercise) => (
              <ExerciseRules key={exercise.id} exercise={exercise} />
            ))}
          </>
        )}
      </Loaded>
    </Group>
  )
}

function ExerciseRules({ exercise }: { exercise: Exercise }) {
  const review = useChange({ success: "Đã lưu." })
  const { is_active: isActive, reviewed_by, reviewed_at } = exercise
  return (
    <details className="text-sm">
      <summary className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 py-1.5 outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
        <span className="flex-1 font-medium">{exercise.name}</span>
        <span className={isActive ? "text-cite" : "text-muted-foreground"}>
          {isActive ? "Đang dùng" : "Chưa duyệt"}
        </span>
      </summary>
      <div className="space-y-4 px-3 pt-1 pb-4">
        <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-3">
          <Fact label="Không được tập khi">
            {exercise.locks.join("\n") || "Không có"}
          </Fact>
          <Fact label="Chưa phù hợp khi">
            {exercise.too_early.join("\n") || "Không có"}
          </Fact>
          <Fact label="Cần thận trọng khi">
            {exercise.cautions.join("\n") || "Không có"}
          </Fact>
          <Fact label="Nguồn tham khảo">{exercise.reference}</Fact>
          <Fact label="Thời lượng một buổi tập">{exercise.usual_time}</Fact>
          {reviewed_by && reviewed_at && (
            <Fact label="Người quyết định">
              {reviewed_by.full_name}, {formatMoment(reviewed_at)}
            </Fact>
          )}
        </dl>
        <FormError error={review.error} />
        <Button
          size="sm"
          variant={isActive ? "outline" : "default"}
          disabled={review.isPending}
          onClick={() =>
            review.mutate({
              method: "PUT",
              path: `/api/exercises/${exercise.id}/review`,
              body: { approved: !isActive },
            })
          }
        >
          {isActive ? "Ngừng sử dụng" : "Duyệt"}
        </Button>
      </div>
    </details>
  )
}

const kindTitles: Record<Setting["kind"], string> = {
  clinical: "Cài đặt chuyên môn",
  technical: "Cài đặt kỹ thuật",
}

function Settings({ kinds }: { kinds: Array<Setting["kind"]> }) {
  const settings = useQuery(clinicQueries.settings())
  const [open, setOpen] = useState<Setting | null>(null)
  return (
    <>
      <Loaded query={settings}>
        {(list) => (
          <>
            {kinds.map((kind) => {
              const theirs = list.filter((it) => it.kind === kind)
              return (
                <Group key={kind} title={kindTitles[kind]}>
                  <ul>
                    {theirs.map((setting) => (
                      <li key={setting.key}>
                        <button
                          type="button"
                          className="flex min-h-11 w-full items-center justify-between gap-4 rounded-lg px-3 py-1.5 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"
                          onClick={() => setOpen(setting)}
                        >
                          <span>{setting.label}</span>
                          <SettingState setting={setting} />
                        </button>
                      </li>
                    ))}
                  </ul>
                </Group>
              )
            })}
          </>
        )}
      </Loaded>
      {open && <SettingDialog setting={open} onClose={() => setOpen(null)} />}
    </>
  )
}

const words: Record<string, string> = {
  receptionist: "Lễ tân",
  main_doctor: "Bác sĩ chính",
}

const show = (value: SettingValue) =>
  typeof value === "boolean"
    ? value
      ? "Có"
      : "Không"
    : typeof value === "string"
      ? (words[value] ?? value)
      : String(value)

/** The value in force, or null while nothing applies. */
const inForce = ({ value, suggested, effect }: Setting) =>
  value ?? (effect === "default" ? suggested : null)

function SettingState({ setting }: { setting: Setting }) {
  const value = inForce(setting)
  return value === null ? (
    <span className="shrink-0 text-muted-foreground">Chưa đặt</span>
  ) : (
    <span className="shrink-0 font-medium tabular-nums">{show(value)}</span>
  )
}

function SettingDialog({
  setting,
  onClose,
}: {
  setting: Setting
  onClose: () => void
}) {
  const id = useId()
  const [text, setText] = useState(
    String(setting.value ?? setting.suggested ?? "")
  )
  const [reason, setReason] = useState("")
  const save = useChange({ success: "Đã lưu.", onDone: onClose })
  const isInForce = inForce(setting) !== null
  const options = setting.is_switch ? ["true", "false"] : setting.choices

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{setting.label}</DialogTitle>
          <DialogDescription>
            {isInForce
              ? "Thay đổi có hiệu lực ngay với mọi người sau khi lưu."
              : "Chưa có giá trị áp dụng cho đến khi bạn lưu."}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate({
              method: "PUT",
              path: `/api/settings/${setting.key}`,
              body: {
                value: setting.is_switch
                  ? text === "true"
                  : setting.choices.length > 0
                    ? text
                    : Number(text),
                reason: reason.trim() || undefined,
              },
            })
          }}
        >
          <Labelled label="Giá trị" htmlFor={`${id}-value`}>
            {options.length > 0 ? (
              <NativeSelect
                id={`${id}-value`}
                className="w-full"
                value={text}
                onChange={(event) => setText(event.target.value)}
              >
                {options.map((option) => (
                  <NativeSelectOption key={option} value={option}>
                    {show(setting.is_switch ? option === "true" : option)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            ) : (
              <Input
                id={`${id}-value`}
                type="number"
                required
                value={text}
                onChange={(event) => setText(event.target.value)}
              />
            )}
          </Labelled>
          {isInForce && (
            <Labelled label="Lý do thay đổi" htmlFor={`${id}-reason`}>
              <Input
                id={`${id}-reason`}
                required
                maxLength={500}
                value={reason}
                onChange={(event) => setReason(event.target.value)}
              />
            </Labelled>
          )}
          <FormError error={save.error} />
          <DialogFooter>
            <Button type="submit" disabled={save.isPending}>
              Lưu
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
