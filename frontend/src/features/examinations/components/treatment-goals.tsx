import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { XIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Fact,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  TextField,
  clinicToday,
  formatBirthDate,
  useChange,
  titled,
} from "@/features/home"
import { FormDialog } from "@/features/training"

import { examinationQueries } from "../api/examinations"
import type { TreatmentGoals as GoalsVersion } from "../api/examinations"

const MAX_GOALS = 10

export function TreatmentGoals({
  episodeId,
  mayRecord,
  isMain,
  isExamined,
}: {
  episodeId: string
  mayRecord: boolean
  isMain: boolean
  isExamined: boolean
}) {
  const goals = useQuery(examinationQueries.goals(episodeId))
  const [startsFrom, setStartsFrom] = useState<GoalsVersion | "nothing">()
  const current = goals.data?.find(({ status }) => status === "confirmed")
  const latest = goals.data?.at(0)
  const proposal = latest?.status === "proposed" ? latest : undefined
  const canRecord = mayRecord && (isExamined || !isMain) && goals.isSuccess

  return (
    <Group
      title="Mục tiêu điều trị"
      actions={
        canRecord && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => setStartsFrom(current ?? "nothing")}
          >
            {isMain ? "Đặt mục tiêu" : "Đề nghị mục tiêu"}
          </Button>
        )
      }
    >
      <Loaded query={goals}>
        {() => (
          <>
            {canRecord && !isMain && (
              <GroupNote>
                Đề nghị mục tiêu trước khi lưu lần khám. Lưu xong, bạn không còn
                xem được hồ sơ này.
              </GroupNote>
            )}
            {current ? (
              <GoalsDetails goals={current} />
            ) : (
              <EmptyState title="Chưa đặt mục tiêu" />
            )}
            {proposal && (
              <div className="border-t">
                <GroupNote
                  action={
                    canRecord &&
                    isMain && (
                      <Button size="sm" onClick={() => setStartsFrom(proposal)}>
                        Dùng đề nghị này
                      </Button>
                    )
                  }
                >
                  {titled(proposal.recorded_by.full_name, "doctor")} khám thay
                  và đề nghị:
                </GroupNote>
                <GoalsDetails goals={proposal} />
              </div>
            )}
          </>
        )}
      </Loaded>
      {startsFrom && (
        <GoalsDialog
          episodeId={episodeId}
          isMain={isMain}
          from={startsFrom === "nothing" ? undefined : startsFrom}
          onClose={() => setStartsFrom(undefined)}
        />
      )}
    </Group>
  )
}

function GoalsDetails({ goals }: { goals: GoalsVersion }) {
  return (
    <div className="space-y-3 px-3 py-3 text-sm">
      <dl>
        <Fact label="Mong muốn của người bệnh">{goals.patient_wish}</Fact>
      </dl>
      <ul className="space-y-2">
        {goals.goals.map((goal) => (
          <li key={goal.id}>
            <span className="font-medium">{goal.activity}</span>
            <span className="block text-muted-foreground">
              {goal.measure} · Xem lại {formatBirthDate(goal.review_on)}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}

const newGoal = () => ({
  id: crypto.randomUUID() as string,
  activity: "",
  measure: "",
  review_on: "",
})

function GoalsDialog({
  episodeId,
  isMain,
  from,
  onClose,
}: {
  episodeId: string
  isMain: boolean
  from?: GoalsVersion
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [wish, setWish] = useState(from?.patient_wish ?? "")
  const [goals, setGoals] = useState(() => from?.goals ?? [newGoal()])
  const save = useChange({
    success: isMain ? "Đã đặt mục tiêu." : "Đã gửi đề nghị cho bác sĩ chính.",
    onDone: onClose,
  })

  return (
    <FormDialog
      title={isMain ? "Đặt mục tiêu điều trị" : "Đề nghị mục tiêu điều trị"}
      description="Mỗi mục tiêu là một việc người bệnh cần làm được, kèm cách đo và ngày xem lại."
      submit={isMain ? "Lưu mục tiêu" : "Gửi đề nghị"}
      error={save.error}
      isDisabled={save.isPending}
      onSubmit={() =>
        save.mutate({
          method: "POST",
          path: `/api/episodes/${episodeId}/treatment-goals`,
          body: {
            client_key: clientKey,
            patient_wish: wish,
            goals: goals.map(({ activity, measure, review_on }) => ({
              activity,
              measure,
              review_on,
            })),
          },
        })
      }
      onClose={onClose}
    >
      <TextField
        label="Mong muốn của người bệnh hoặc người đại diện"
        required
        error="Hãy nhập mong muốn của người bệnh."
        value={wish}
        onChange={setWish}
      />
      {goals.map((goal, i) => {
        const field = (name: "activity" | "measure" | "review_on") => ({
          id: `${goal.id}-${name}`,
          value: goal[name],
          required: true,
          onChange: (event: { target: { value: string } }) =>
            setGoals(
              goals.map((it) =>
                it === goal ? { ...goal, [name]: event.target.value } : it
              )
            ),
        })
        return (
          <fieldset key={goal.id} className="space-y-3 border-t pt-3">
            <legend className="sr-only">Mục tiêu {i + 1}</legend>
            <div className="flex items-end gap-2">
              <div className="min-w-0 flex-1">
                <Labelled
                  label="Việc cần làm được"
                  htmlFor={`${goal.id}-activity`}
                  error="Hãy nhập việc người bệnh cần làm được."
                >
                  <Input
                    {...field("activity")}
                    pattern=".*\S.*"
                    maxLength={500}
                  />
                </Labelled>
              </div>
              {goals.length > 1 && (
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={`Bỏ mục tiêu ${i + 1}`}
                  onClick={() => setGoals(goals.filter((it) => it !== goal))}
                >
                  <XIcon aria-hidden />
                </Button>
              )}
            </div>
            <Labelled
              label="Cách đo"
              htmlFor={`${goal.id}-measure`}
              error="Hãy nhập cách đo."
            >
              <Input {...field("measure")} pattern=".*\S.*" maxLength={500} />
            </Labelled>
            <Labelled
              label="Ngày xem lại"
              htmlFor={`${goal.id}-review_on`}
              error="Hãy chọn một ngày từ hôm nay trở đi."
            >
              <Input {...field("review_on")} type="date" min={clinicToday()} />
            </Labelled>
          </fieldset>
        )
      })}
      {goals.length < MAX_GOALS && (
        <Button
          variant="outline"
          size="sm"
          onClick={() => setGoals([...goals, newGoal()])}
        >
          Thêm mục tiêu
        </Button>
      )}
    </FormDialog>
  )
}
