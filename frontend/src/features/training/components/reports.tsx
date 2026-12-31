import { useQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import {
  Group,
  Loaded,
  alertLevelLabels,
  formatMoment,
  symptomLabels,
} from "@/features/home"

import { trainingQueries } from "../api/training"

/** Whenever somebody reported that the patient feels unwell. Signs that are only recorded show nowhere else. */
export function Reports({ episodeId }: { episodeId: string }) {
  const reports = useQuery(trainingQueries.reports(episodeId))
  return (
    <Group title="Các lần báo không ổn" count={reports.data?.length}>
      <Loaded query={reports}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState title="Chưa có lần báo nào" />
          ) : (
            <ul>
              {list.map((it) => (
                <li
                  key={it.id}
                  className="flex min-h-9 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
                >
                  <span className="text-muted-foreground tabular-nums">
                    {formatMoment(it.reported_at)}
                  </span>
                  <span className="font-medium">
                    {alertLevelLabels[it.level]}
                  </span>
                  <span className="min-w-0 break-words">
                    {it.symptoms.map((name) => symptomLabels[name]).join(", ")}
                    {it.note && `. ${it.note}`}
                  </span>
                  <span className="ml-auto text-muted-foreground">
                    {it.reported_by.full_name}
                  </span>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
    </Group>
  )
}
