import { useQuery } from "@tanstack/react-query"
import { BellIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"

import { homeQueries, useReadNotification } from "../api/home"
import { formatMoment } from "../clinic-time"

/** The latest notifications. Choosing one marks it as read. */
export function NotificationsMenu({
  triggerClassName,
}: {
  triggerClassName: string
}) {
  const { data, isError } = useQuery(homeQueries.notifications())
  const read = useReadNotification()
  const unread = data?.unread_count ?? 0

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            className={cn("relative size-10", triggerClassName)}
          />
        }
        aria-label={unread > 0 ? `Thông báo, ${unread} chưa đọc` : "Thông báo"}
      >
        <BellIcon aria-hidden className="size-5" />
        {unread > 0 && (
          <span
            aria-hidden
            className="absolute top-0.5 right-0 min-w-4.5 rounded-full bg-white px-1 text-center text-[0.6875rem] leading-4.5 font-semibold text-lagoon tabular-nums"
          >
            {unread > 99 ? "99+" : unread}
          </span>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="max-h-[min(28rem,var(--available-height))] w-88 max-w-[calc(100vw-2rem)]"
      >
        {data?.notifications.map((item) => (
          <DropdownMenuItem
            key={item.id}
            closeOnClick={false}
            className="items-start gap-3 py-2.5"
            onClick={() => {
              if (!item.read_at) read.mutate(item.id)
            }}
          >
            <span
              className={cn(
                "mt-1.5 size-2 shrink-0 rounded-full",
                !item.read_at && "bg-cite"
              )}
            />
            <span className="min-w-0 flex-1">
              {!item.read_at && <span className="sr-only">Chưa đọc: </span>}
              <span className={cn("block", !item.read_at && "font-medium")}>
                {item.title}
              </span>
              <span className="block text-muted-foreground">{item.body}</span>
              <span className="block text-xs text-muted-foreground">
                {formatMoment(item.created_at)}
              </span>
            </span>
          </DropdownMenuItem>
        ))}
        {data?.notifications.length === 0 && !isError && (
          <EmptyState icon={BellIcon} title="Chưa có thông báo nào" />
        )}
        {(isError || !data) && (
          <p className="px-3 py-6 text-center text-sm text-muted-foreground">
            {isError ? "Không tải được thông báo." : "Đang tải…"}
          </p>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
