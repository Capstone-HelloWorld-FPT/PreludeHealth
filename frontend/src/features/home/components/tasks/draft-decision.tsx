import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { ExpiredSource } from "@/components/expired-source"
import { Badge } from "@/components/ui/badge"

import { homeQueries, useChange } from "../../api/home"
import { AiSuggestion, DroppedSuggestions } from "../ai-suggestion"
import type { RoadmapVersionDetail, WaitingDraft } from "../../types"
import { DecisionFooter, Fact, FormError, Loaded, TextField } from "./parts"

export function DraftDecision({
  draft,
  onDone,
}: {
  draft: WaitingDraft
  onDone: () => void
}) {
  const detail = useQuery(homeQueries.roadmapVersion(draft.id))
  const [reason, setReason] = useState("")
  const decide = useChange({ success: "Đã lưu quyết định của bạn.", onDone })

  return (
    <>
      <Loaded query={detail}>
        {({ version, changes_from_current: changes }) => (
          <div className="space-y-4">
            {version.name && (
              <dl>
                <Fact label="Tên phiên bản">{version.name}</Fact>
              </dl>
            )}
            {changes.removed.length > 0 && (
              <dl>
                <Fact label="Đã bỏ khỏi lộ trình đang dùng">
                  {changes.removed.join(", ")}
                </Fact>
              </dl>
            )}
            <ul className="divide-y border-y">
              {version.items.map((item) => (
                <Exercise
                  key={item.id}
                  item={item}
                  change={
                    changes.added.includes(item.name)
                      ? "Mới"
                      : changes.changed.includes(item.name)
                        ? "Đã sửa"
                        : null
                  }
                />
              ))}
            </ul>
            <DroppedSuggestions list={version.dropped_suggestions} />
          </div>
        )}
      </Loaded>
      <TextField
        label="Lý do"
        hint="Bắt buộc khi từ chối."
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Duyệt"
        reason={reason}
        isPending={decide.isPending}
        // Nobody approves exercises they haven't seen.
        cannotAccept={!detail.data}
        onDecide={(approved) =>
          decide.mutate({
            method: "PUT",
            path: `/api/roadmap-versions/${draft.id}/decision`,
            body: { approved, reason: reason.trim() || undefined },
          })
        }
      />
    </>
  )
}

export function Exercise({
  item,
  change,
}: {
  item: RoadmapVersionDetail["version"]["items"][number]
  change: string | null
}) {
  const home = [
    item.home_times_per_day !== null && `${item.home_times_per_day} lần/ngày`,
    item.home_support,
    item.home_stop_when && `dừng khi: ${item.home_stop_when}`,
  ].filter(Boolean)

  return (
    <li className="space-y-1 py-3">
      <p className="flex flex-wrap items-center gap-2 font-medium">
        {item.name}
        {change && <Badge variant="outline">{change}</Badge>}
        {item.group === "caution" && (
          <Badge variant="destructive">Thận trọng</Badge>
        )}
      </p>
      {item.origin === "ai" && <AiSuggestion reason={item.ai_reason} />}
      <p>
        {item.dose ?? (
          <span className="text-destructive">Chưa ghi liều lượng</span>
        )}
        {item.frequency && `, ${item.frequency}`}
      </p>
      {item.stop_signs && <p>Dấu hiệu cần dừng: {item.stop_signs}</p>}
      {item.safety_note && <p>Lưu ý an toàn: {item.safety_note}</p>}
      {item.is_home && (
        <p>Tập tại nhà{home.length > 0 && `: ${home.join(", ")}`}</p>
      )}
      {item.citations.length > 0 && (
        <details className="text-muted-foreground">
          <summary className="cursor-pointer">
            Nguồn tham khảo ({item.citations.length})
          </summary>
          <ul className="mt-2 space-y-2">
            {item.citations.map((source, index) => (
              <li key={index}>
                <q>{source.quote}</q>
                <span className="block text-xs">
                  {source.document_title} ({source.document_number}),{" "}
                  {source.heading}
                  {source.page !== null && `, trang ${source.page}`}
                </span>
                {!source.is_in_force && <ExpiredSource />}
              </li>
            ))}
          </ul>
        </details>
      )}
    </li>
  )
}
