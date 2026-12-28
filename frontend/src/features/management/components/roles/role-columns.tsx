import { createColumnHelper } from "@tanstack/react-table"

import { Badge } from "@/components/ui/badge"

import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { formatDate } from "../shared/format"
import { RoleRowMenu } from "./role-row-menu"
import type { DataTableFeatures } from "../data-table/features"
import type { Role } from "../../types"

const helper = createColumnHelper<DataTableFeatures, Role>()

// The columns are made again when the roles change. A new function here would close the sheet that is open.
const ActionsCell = ({ row }: { row: { original: Role } }) => (
  <RoleRowMenu role={row.original} />
)

/** Columns for the roles table; `roles` resolves parent ids to names. */
export function roleColumns(roles: Array<Role>) {
  const names = new Map(roles.map((role) => [role.id, role.label]))

  return helper.columns([
    helper.accessor("label", {
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Vai trò" />
      ),
      cell: ({ row }) => (
        <div className="flex flex-col">
          <span className="flex items-center gap-1.5 font-medium">
            {row.original.label}
            {row.original.is_default && (
              <Badge
                variant="secondary"
                title="Mọi tài khoản đều có vai trò này"
              >
                Mặc định
              </Badge>
            )}
          </span>
          <code className="text-xs text-muted-foreground">
            {row.original.name}
          </code>
        </div>
      ),
      sortFn: "text",
      enableHiding: false,
      meta: { label: "Vai trò" },
    }),
    helper.accessor((role) => role.description ?? "", {
      id: "description",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Mô tả" />
      ),
      cell: ({ getValue }) =>
        getValue() ? (
          <span className="inline-block max-w-72 truncate align-middle">
            {getValue()}
          </span>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
      sortFn: "text",
      meta: { label: "Mô tả", className: "hidden lg:table-cell" },
    }),
    helper.accessor("weight", {
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Độ ưu tiên" />
      ),
      cell: ({ getValue }) => (
        <span className="tabular-nums">{getValue()}</span>
      ),
      sortFn: "basic",
      enableGlobalFilter: false,
      meta: { label: "Độ ưu tiên" },
    }),
    helper.accessor(
      (role) =>
        role.parents
          .map((link) => names.get(link.parent_role_id) ?? "")
          .join(", "),
      {
        id: "parents",
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title="Kế thừa từ" />
        ),
        cell: ({ row }) =>
          row.original.parents.length === 0 ? (
            <span className="text-muted-foreground">—</span>
          ) : (
            <div className="flex flex-wrap gap-1">
              {row.original.parents.map((link) => (
                <Badge key={link.id} variant="outline">
                  {names.get(link.parent_role_id) ?? `#${link.parent_role_id}`}
                </Badge>
              ))}
            </div>
          ),
        sortFn: "text",
        meta: { label: "Kế thừa từ", className: "hidden md:table-cell" },
      }
    ),
    helper.accessor((role) => role.permissions.length, {
      id: "permissions",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Quyền" />
      ),
      cell: ({ getValue }) => (
        <span className="tabular-nums">{getValue()}</span>
      ),
      sortFn: "basic",
      enableGlobalFilter: false,
      meta: { label: "Quyền" },
    }),
    helper.accessor("created_at", {
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Ngày tạo" />
      ),
      cell: ({ getValue }) => (
        <span className="tabular-nums">{formatDate(new Date(getValue()))}</span>
      ),
      sortFn: "text",
      enableGlobalFilter: false,
      meta: { label: "Ngày tạo", className: "hidden xl:table-cell" },
    }),
    helper.display({
      id: "actions",
      cell: ActionsCell,
      meta: { className: "w-10" },
    }),
  ])
}
