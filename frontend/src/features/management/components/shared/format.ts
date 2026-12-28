import { ApiError } from "@/features/auth"

import type { PermissionCatalog, PermissionDefinition } from "../../types"

export const formatDate = new Intl.DateTimeFormat("vi-VN", {
  dateStyle: "long",
}).format

export const formatDateTime = new Intl.DateTimeFormat("vi-VN", {
  dateStyle: "medium",
  timeStyle: "short",
  hour12: false,
}).format

export function errorMessage(error: unknown) {
  if (!(error instanceof ApiError)) {
    return "Không thể kết nối máy chủ. Thử lại sau."
  }
  if (error.status === 403) {
    return "Tài khoản của bạn không có quyền thực hiện thao tác này."
  }
  if (error.status === 404) {
    return "Mục này không còn tồn tại. Danh sách đã được làm mới."
  }
  const firstFieldError = Object.values(error.errors ?? {})
    .at(0)
    ?.at(0)
  return firstFieldError ?? error.message
}

/** Human label for a stored node: a catalog permission, a module wildcard, or `*`. */
export function describeNode(
  node: string,
  catalog: PermissionCatalog | undefined
) {
  if (node === "*") return "Mọi quyền"

  for (const module of catalog?.modules ?? []) {
    if (module.wildcard === node) return `Mọi quyền · ${module.label}`
    const permission = module.permissions.find((item) => item.node === node)
    if (permission) return permission.label
  }

  return node
}

export function findPermission(
  node: string,
  catalog: PermissionCatalog | undefined
): PermissionDefinition | undefined {
  return catalog?.modules
    .flatMap((module) => module.permissions)
    .find((permission) => permission.node === node)
}

/** Converts a `datetime-local` value into the RFC 3339 instant the API expects. */
export function toInstant(local: string) {
  return local ? new Date(local).toISOString() : undefined
}
