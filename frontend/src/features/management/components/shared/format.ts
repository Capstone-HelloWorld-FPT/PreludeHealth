import { ApiError } from "@/features/auth"

import type { PermissionCatalog, PermissionDefinition } from "../../types"

export const formatDate = new Intl.DateTimeFormat("en", { dateStyle: "long" })
  .format

export const formatDateTime = new Intl.DateTimeFormat("en", {
  dateStyle: "medium",
  timeStyle: "short",
}).format

export function errorMessage(error: unknown) {
  if (!(error instanceof ApiError)) {
    return "Couldn't reach the server. Try again later."
  }
  if (error.status === 403) {
    return "Your account isn't allowed to do this."
  }
  if (error.status === 404) {
    return "This no longer exists. The list has been refreshed."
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
  if (node === "*") return "Every permission"

  for (const module of catalog?.modules ?? []) {
    if (module.wildcard === node) return `Every permission · ${module.label}`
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
