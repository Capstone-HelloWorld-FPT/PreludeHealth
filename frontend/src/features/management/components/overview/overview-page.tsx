import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowRightIcon } from "lucide-react"
import type { ReactNode } from "react"

import { Badge } from "@/components/ui/badge"
import { Skeleton } from "@/components/ui/skeleton"

import { managementQueries } from "../../api/management"
import { formatDate } from "../shared/format"
import { UserAvatar } from "@/components/user-avatar"
import type { ManagementPath } from "../layout/nav-items"

const RECENT_USERS = 6

export function OverviewPage() {
  const users = useQuery({ ...managementQueries.users(), retry: false })
  const roles = useQuery({ ...managementQueries.roles(), retry: false })
  const catalog = useQuery({ ...managementQueries.catalog(), retry: false })

  const pending = users.data?.filter((user) => !user.email_verified_at).length
  const withoutRole = users.data?.filter(
    (user) => user.roles.length === 0
  ).length
  const permissions = catalog.data?.modules.reduce(
    (total, module) => total + module.permissions.length,
    0
  )
  const recent = [...(users.data ?? [])]
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
    .slice(0, RECENT_USERS)

  return (
    <div className="flex flex-1 flex-col">
      <dl className="grid grid-cols-2 border-b lg:grid-cols-4 [&>*]:border-r lg:[&>*:last-child]:border-r-0 [&>*:nth-child(-n+2)]:border-b lg:[&>*:nth-child(-n+2)]:border-b-0 [&>*:nth-child(2n)]:border-r-0 lg:[&>*:nth-child(2n)]:border-r">
        <Stat
          label="Người dùng"
          value={users.data?.length}
          loading={users.isPending}
          to="/management/users"
        />
        <Stat
          label="Chờ xác minh"
          value={pending}
          loading={users.isPending}
          to="/management/users"
        />
        <Stat
          label="Vai trò"
          value={roles.data?.length}
          loading={roles.isPending}
          to="/management/roles"
        />
        <Stat
          label="Quyền trong danh mục"
          value={permissions}
          loading={catalog.isPending}
          to="/management/permissions"
        />
      </dl>

      <div className="grid flex-1 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <Panel title="Người dùng mới" to="/management/users">
          {users.isError ? (
            <Unavailable />
          ) : (
            <ul className="divide-y">
              {recent.map((user) => (
                <li key={user.id} className="flex items-center gap-3 px-4 py-3">
                  <UserAvatar id={user.id} />
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">{user.full_name}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {user.email}
                    </p>
                  </div>
                  <span className="hidden text-sm text-muted-foreground tabular-nums sm:block">
                    {formatDate(new Date(user.created_at))}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Panel>

        <Panel
          title="Vai trò"
          to="/management/roles"
          className="border-t lg:border-t-0 lg:border-l"
        >
          {roles.isError ? (
            <Unavailable />
          ) : (
            <ul className="divide-y">
              {roles.data?.map((role) => (
                <li key={role.id} className="flex items-center gap-3 px-4 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">{role.label}</p>
                    <code className="text-xs text-muted-foreground">
                      {role.name}
                    </code>
                  </div>
                  <Badge variant="outline" className="tabular-nums">
                    {role.permissions.length} quyền
                  </Badge>
                </li>
              ))}
            </ul>
          )}
          {withoutRole !== undefined && withoutRole > 0 && (
            <p className="border-t px-4 py-3 text-sm text-muted-foreground">
              {withoutRole} người dùng chưa có vai trò nào ngoài vai trò mặc
              định.
            </p>
          )}
        </Panel>
      </div>
    </div>
  )
}

function Stat({
  label,
  value,
  loading,
  to,
}: {
  label: string
  value: number | undefined
  loading: boolean
  to: ManagementPath
}) {
  return (
    <Link
      to={to}
      className="group flex flex-col gap-1 px-4 py-4 transition-colors hover:bg-muted/40"
    >
      <dt className="text-[0.8125rem] text-muted-foreground">{label}</dt>
      <dd className="text-2xl font-semibold tabular-nums">
        {loading ? (
          <Skeleton className="h-8 w-14" />
        ) : (
          (value ?? <span className="text-muted-foreground">—</span>)
        )}
      </dd>
    </Link>
  )
}

function Panel({
  title,
  to,
  className,
  children,
}: {
  title: string
  to: ManagementPath
  className?: string
  children: ReactNode
}) {
  return (
    <section className={className}>
      <div className="flex h-10 items-center justify-between border-b bg-muted/40 px-4">
        <h2 className="text-[0.8125rem] font-medium text-muted-foreground">
          {title}
        </h2>
        <Link
          to={to}
          className="inline-flex items-center gap-1 text-[0.8125rem] text-muted-foreground hover:text-foreground"
        >
          Xem tất cả
          <ArrowRightIcon aria-hidden className="size-3.5" />
        </Link>
      </div>
      {children}
    </section>
  )
}

function Unavailable() {
  return (
    <p className="px-4 py-6 text-sm text-muted-foreground">
      Không thể tải mục này hoặc bạn không có quyền xem.
    </p>
  )
}
