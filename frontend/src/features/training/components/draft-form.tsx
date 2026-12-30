import { useId, useRef, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"

import { ExpiredSource } from "@/components/expired-source"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  RequiredNote,
  AiSuggestion,
  FormError,
  GroupNote,
  Labelled,
  Loaded,
  StillMissing,
  checkFields,
  TextField,
  useChange,
} from "@/features/home"

import { trainingQueries } from "../api/training"
import type { Citation, ExerciseOption, RoadmapItem } from "../api/training"
import { DraftOrder } from "./draft-order"
import {
  OptionRow,
  exerciseKey,
  groupLabels,
  mayBeUsed,
} from "./exercise-options"

const days = ["T2", "T3", "T4", "T5", "T6", "T7", "CN"]

type Entry = {
  technique_id: string
  body_region: ExerciseOption["body_region"]
  dose: string
  frequency: string
  stopSigns: string
  safetyNote: string
  isSelfChecked: boolean
  isHome: boolean
  days: Array<number>
  times: string
  support: string
  stopWhen: string
  sources: Array<number>
}

const toEntry = (
  { technique_id, body_region }: ExerciseOption | RoadmapItem,
  item?: RoadmapItem
): Entry => ({
  technique_id,
  body_region,
  dose: item?.dose ?? "",
  frequency: item?.frequency ?? "",
  stopSigns: item?.stop_signs ?? "",
  safetyNote: item?.safety_note ?? "",
  isSelfChecked: item?.is_self_checked ?? false,
  isHome: item?.is_home ?? false,
  days: item?.is_home ? item.home_days : [1, 2, 3, 4, 5, 6, 7],
  times: String(item?.home_times_per_day ?? 2),
  support: item?.home_support ?? "",
  stopWhen: item?.home_stop_when ?? "",
  sources: item?.citations.map((it) => it.passage_id) ?? [],
})

function wayToSettle(
  code: string,
  ways: {
    onExamine?: () => void
    onAssess?: () => void
    onOpenTasks?: () => void
  }
) {
  switch (code) {
    case "barthel_missing":
      return { label: "Chỉ định lượng giá", open: ways.onAssess }
    case "stage_proposed":
      return { label: "Mở việc cần làm", open: ways.onOpenTasks }
    case "missing_data":
    case "examination_incomplete":
    case "not_outpatient_fit":
      return { label: "Khám mới", open: ways.onExamine }
    default:
      return null
  }
}

/**
 * Chooses the exercises of a draft. `last` is what it starts from: the draft
 * itself, or the roadmap in use. What an outdated draft had goes before the
 * roadmap in use.
 */
export function DraftForm(props: {
  episodeId: string
  draftId?: string
  name?: string
  last: Array<RoadmapItem>
  onClose: () => void
  onExamine?: () => void
  onAssess?: () => void
  onOpenTasks?: () => void
}) {
  const options = useQuery(trainingQueries.options(props.episodeId))
  return (
    <Loaded query={options}>
      {({ missing, options: list, carried_items: carried }) => {
        const back = (
          <Button variant="outline" size="sm" onClick={props.onClose}>
            Quay lại
          </Button>
        )
        if (missing.length > 0) {
          return (
            <GroupNote action={back}>
              Chưa soạn được lộ trình:
              {missing.map(({ code, message }) => {
                const way = wayToSettle(code, props)
                return (
                  <span
                    key={code}
                    className="mt-1 flex flex-wrap items-center gap-x-2"
                  >
                    {message}
                    {way?.open && (
                      <Button variant="link" size="sm" onClick={way.open}>
                        {way.label}
                      </Button>
                    )}
                  </span>
                )
              })}
            </GroupNote>
          )
        }
        if (list.length === 0) {
          return (
            <GroupNote action={back}>
              Phòng khám chưa duyệt bài tập nào. Trưởng khoa thực hiện mục này
              trong phần Phòng khám.
            </GroupNote>
          )
        }
        const isCarried = !props.draftId && carried.length > 0
        return (
          <>
            {isCarried && (
              <GroupNote>
                Đã điền lại những gì bạn viết trong bản nháp trước lần khám mới.
              </GroupNote>
            )}
            <Exercises
              {...props}
              last={isCarried ? carried : props.last}
              options={list}
            />
          </>
        )
      }}
    </Loaded>
  )
}

function Exercises({
  episodeId,
  draftId,
  name: savedName,
  last,
  options,
  onClose,
}: {
  episodeId: string
  draftId?: string
  name?: string
  last: Array<RoadmapItem>
  options: Array<ExerciseOption>
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const mayUse = (item: RoadmapItem) =>
    options.some(
      (option) => exerciseKey(option) === exerciseKey(item) && mayBeUsed(option)
    )
  const withoutLimb = last.filter(
    (item) =>
      item.body_region === "" &&
      options.some(
        (option) =>
          option.technique_id === item.technique_id && option.body_region !== ""
      )
  )
  const [entries, setEntries] = useState(() =>
    last.filter(mayUse).map((item) => ({
      ...toEntry(item, item),
      isSelfChecked: draftId !== undefined && item.is_self_checked,
    }))
  )
  const [name, setName] = useState(savedName ?? "")
  const nameId = useId()
  const [searched, setSearched] = useState<Array<string>>([])
  const sources = useQuery({
    ...trainingQueries.sources(episodeId, searched),
    enabled: searched.length > 0,
  })
  const queryClient = useQueryClient()
  const save = useChange({
    success: "Đã lưu bản nháp.",
    onDone: async () => {
      const { queryKey } = trainingQueries.versions(episodeId)
      await queryClient.invalidateQueries({ queryKey })
      onClose()
    },
  })
  const [askKey] = useState(() => crypto.randomUUID())
  const hasEdited = useRef(false)
  const ask = useChange({
    success: "AI đã soạn bản nháp.",
    onDone: async () => {
      const { queryKey } = trainingQueries.versions(episodeId)
      await queryClient.invalidateQueries({ queryKey })
    },
  })
  const groups = [...new Set(options.map((option) => option.group))]
  const edit = (next: Array<Entry>) => {
    hasEdited.current = true
    setEntries(next)
  }
  const change = (key: string, part: Partial<Entry>) =>
    edit(
      entries.map((it) => (exerciseKey(it) === key ? { ...it, ...part } : it))
    )

  return (
    <form
      aria-label="Bản nháp lộ trình"
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        if (!checkFields(event.currentTarget.elements)) return
        const items = entries.map((it) => ({
          technique_id: it.technique_id,
          body_region: it.body_region || undefined,
          dose: it.dose,
          frequency: it.frequency,
          stop_signs: it.stopSigns,
          safety_note: it.safetyNote,
          is_self_checked: it.isSelfChecked,
          is_home: it.isHome,
          ...(it.isHome && {
            home_days: it.days,
            home_times_per_day: Number(it.times) || undefined,
            home_support: it.support,
            home_stop_when: it.stopWhen,
          }),
          passage_ids: it.sources,
        }))
        save.mutate(
          draftId
            ? {
                method: "PUT",
                path: `/api/roadmap-versions/${draftId}/items`,
                body: { name, items },
              }
            : {
                method: "POST",
                path: `/api/episodes/${episodeId}/roadmap-drafts`,
                body: { client_key: clientKey, name, items },
              }
        )
      }}
    >
      {ask.isSuccess ? (
        <GroupNote
          action={
            <Button size="sm" onClick={onClose}>
              Xem bản nháp của AI
            </Button>
          }
        >
          AI đã soạn xong một bản nháp. Lưu bản nháp ở đây sẽ thay bản đó.
        </GroupNote>
      ) : (
        !draftId && (
          <GroupNote
            action={
              <Button
                variant="outline"
                size="sm"
                disabled={ask.isPending}
                onClick={() =>
                  ask.mutate(
                    {
                      method: "POST",
                      path: `/api/episodes/${episodeId}/roadmap-suggestions`,
                      body: { client_key: askKey },
                    },
                    {
                      onSuccess: () => {
                        if (!hasEdited.current) onClose()
                      },
                    }
                  )
                }
              >
                {ask.isPending ? "AI đang soạn…" : "Nhờ AI gợi ý"}
              </Button>
            }
          >
            {ask.isPending
              ? "Chờ tối đa 45 giây. Bạn vẫn lập tay được ở dưới."
              : "AI chọn bài trong nhóm Phù hợp. Liều lượng vẫn do bạn ghi."}
          </GroupNote>
        )
      )}
      <div className="px-3">
        <FormError error={ask.error} />
      </div>
      {withoutLimb.map((item) => (
        <GroupNote key={item.id}>
          Hãy chọn vùng tập cho bài: {item.name}.
        </GroupNote>
      ))}
      {entries.length === 0 && (
        <StillMissing
          label="Bài tập trong bản nháp"
          error="Hãy chọn ít nhất một bài tập."
        />
      )}
      {groups.map((group) => (
        <details
          key={group}
          open={group !== "locked" && group !== "not_yet"}
          className="mt-2"
        >
          <summary className="min-h-9 cursor-pointer rounded-lg px-3 py-2 text-sm font-medium outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
            {groupLabels[group]}{" "}
            <span className="text-muted-foreground tabular-nums">
              {options.filter((option) => option.group === group).length}
            </span>
          </summary>
          <ul className="divide-y">
            {options
              .filter((option) => option.group === group)
              .map((option) => {
                const key = exerciseKey(option)
                const techniqueId = option.technique_id
                const entry = entries.find((it) => exerciseKey(it) === key)
                const before = last.find((it) => exerciseKey(it) === key)
                const known = before?.citations ?? []
                const found =
                  sources.data?.find((it) => it.technique_id === techniqueId)
                    ?.citations ?? []
                return (
                  <li key={key} className="py-1">
                    <OptionRow
                      option={option}
                      isChosen={entry !== undefined}
                      onChoose={(isChosen) =>
                        edit(
                          isChosen
                            ? [...entries, toEntry(option)]
                            : entries.filter((it) => exerciseKey(it) !== key)
                        )
                      }
                    />
                    {entry && before?.origin === "ai" && (
                      <div className="px-3 sm:pl-10">
                        <AiSuggestion reason={before.ai_reason} />
                      </div>
                    )}
                    {entry && (
                      <EntryFields
                        entry={entry}
                        option={option}
                        sources={[
                          ...known,
                          ...found.filter((it) =>
                            known.every(
                              (old) => old.passage_id !== it.passage_id
                            )
                          ),
                        ]}
                        hasSearched={
                          sources.isSuccess && searched.includes(techniqueId)
                        }
                        onChange={(part) => change(key, part)}
                      />
                    )}
                  </li>
                )
              })}
          </ul>
        </details>
      ))}
      <div className="mt-4 px-3">
        <Labelled
          label="Tên phiên bản"
          htmlFor={nameId}
          hint="Để trống thì hệ thống tự đặt tên."
        >
          <Input
            id={nameId}
            maxLength={100}
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </Labelled>
      </div>
      {entries.length > 0 && (
        <DraftOrder chosen={entries} options={options} onChange={edit} />
      )}
      <div className="mt-4 space-y-4 px-3">
        <FormError error={save.error ?? sources.error} />
        <RequiredNote />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="outline"
            className="mr-auto"
            disabled={entries.length === 0 || sources.isFetching}
            onClick={() => {
              const techniques = entries.map((it) => it.technique_id)
              setSearched([...new Set(techniques)])
            }}
          >
            {sources.isFetching ? "Đang tìm…" : "Tìm nguồn"}
          </Button>
          <Button variant="outline" onClick={onClose}>
            Hủy
          </Button>
          <Button type="submit" disabled={save.isPending}>
            Lưu bản nháp
          </Button>
        </div>
      </div>
    </form>
  )
}

function EntryFields({
  entry,
  option,
  sources,
  hasSearched,
  onChange,
}: {
  entry: Entry
  option: ExerciseOption
  sources: Array<Citation>
  hasSearched: boolean
  onChange: (part: Partial<Entry>) => void
}) {
  const id = useId()
  const text = (name: "dose" | "frequency" | "times") => ({
    id: `${id}-${name}`,
    value: entry[name],
    onChange: (event: { target: { value: string } }) =>
      onChange({ [name]: event.target.value }),
  })

  return (
    <div className="grid gap-4 px-3 pt-1 pb-4 sm:grid-cols-2 sm:pl-10">
      <Labelled
        label="Liều lượng"
        htmlFor={`${id}-dose`}
        hint={
          option.usual_time
            ? `${option.reference} ghi ${option.usual_time} mỗi buổi tập.`
            : `${option.reference} không ghi thời lượng.`
        }
      >
        <Input {...text("dose")} maxLength={500} />
      </Labelled>
      <Labelled label="Tần suất" htmlFor={`${id}-frequency`}>
        <Input {...text("frequency")} maxLength={200} />
      </Labelled>
      <TextField
        label="Dừng khi"
        value={entry.stopSigns}
        onChange={(stopSigns) => onChange({ stopSigns })}
      />
      <TextField
        label={
          option.group === "caution"
            ? "Lý do và cách đảm bảo an toàn"
            : "Lưu ý an toàn (không bắt buộc)"
        }
        value={entry.safetyNote}
        onChange={(safetyNote) => onChange({ safetyNote })}
      />
      {option.needs_self_check && (
        <label className="flex cursor-pointer items-center gap-3 px-1 text-sm sm:col-span-2">
          <Checkbox
            checked={entry.isSelfChecked}
            onCheckedChange={(isSelfChecked) => onChange({ isSelfChecked })}
          />
          Đã tự kiểm chống chỉ định
        </label>
      )}
      <label className="flex cursor-pointer items-center gap-3 px-1 text-sm sm:col-span-2">
        <Checkbox
          checked={entry.isHome}
          onCheckedChange={(isHome) => onChange({ isHome })}
        />
        Tập thêm tại nhà
      </label>
      {entry.isHome && (
        <>
          <fieldset>
            <legend className="px-1 text-xs text-muted-foreground">
              Các ngày
            </legend>
            <div className="mt-1 flex flex-wrap gap-1">
              {days.map((name, i) => {
                const isOn = entry.days.includes(i + 1)
                return (
                  <Button
                    key={name}
                    size="sm"
                    variant={isOn ? "default" : "outline"}
                    aria-pressed={isOn}
                    onClick={() =>
                      onChange({
                        days: isOn
                          ? entry.days.filter((day) => day !== i + 1)
                          : [...entry.days, i + 1],
                      })
                    }
                  >
                    {name}
                  </Button>
                )
              })}
            </div>
          </fieldset>
          <Labelled
            label="Số lần mỗi ngày"
            htmlFor={`${id}-times`}
            error="Hãy nhập số lần từ 1 đến 10."
          >
            <Input {...text("times")} type="number" required min={1} max={10} />
          </Labelled>
          <TextField
            label="Người hỗ trợ tại nhà"
            value={entry.support}
            onChange={(support) => onChange({ support })}
          />
          <TextField
            label="Dừng tập tại nhà khi"
            value={entry.stopWhen}
            onChange={(stopWhen) => onChange({ stopWhen })}
          />
        </>
      )}
      {(sources.length > 0 || hasSearched) && (
        <fieldset className="text-sm sm:col-span-2">
          <legend className="px-1 text-xs text-muted-foreground">
            Nguồn tham khảo
          </legend>
          {sources.length === 0 ? (
            <p className="px-1 text-muted-foreground">
              Thư viện chưa có đoạn nào về bài tập này.
            </p>
          ) : (
            <ul>
              {sources.map((source) => (
                <li key={source.passage_id}>
                  <label className="flex cursor-pointer gap-3 rounded-lg px-1 py-2 hover:bg-muted/50">
                    <Checkbox
                      className="mt-0.5"
                      checked={entry.sources.includes(source.passage_id)}
                      onCheckedChange={(isUsed) =>
                        onChange({
                          sources: isUsed
                            ? [...entry.sources, source.passage_id]
                            : entry.sources.filter(
                                (it) => it !== source.passage_id
                              ),
                        })
                      }
                    />
                    <span className="min-w-0">
                      <span className="block font-medium">
                        {source.document_number}
                        {source.page && `, trang ${source.page}`}
                      </span>
                      {!source.is_in_force && <ExpiredSource />}
                      <span className="line-clamp-3 text-muted-foreground">
                        {source.quote}
                      </span>
                    </span>
                  </label>
                </li>
              ))}
            </ul>
          )}
        </fieldset>
      )}
    </div>
  )
}
