import { queryOptions } from "@tanstack/react-query"

import { apiFetch } from "@/features/auth"

import type {
  AuditLog,
  Guideline,
  GuidelineAnswer,
  GuidelineDetails,
  GuidelineOutline,
  GuidelinePayload,
  ManagedUser,
  NodeGrantPayload,
  PermissionCatalog,
  Role,
  RolePayload,
  RoleUpdatePayload,
  UserAccess,
} from "../types"

// Every key starts with "management": a role change can alter any user's
// effective permissions, so mutations simply invalidate the whole tree.
export const managementKeys = {
  all: ["management"] as const,
  users: ["management", "users"] as const,
  userAccess: (userId: number) =>
    ["management", "users", userId, "access"] as const,
  roles: ["management", "roles"] as const,
  catalog: ["management", "catalog"] as const,
  guidelines: ["management", "guidelines"] as const,
  guideline: (guidelineId: number) =>
    ["management", "guidelines", guidelineId] as const,
  outline: (revisionId: number) =>
    ["management", "guidelines", "outline", revisionId] as const,
  auditLogs: ["management", "audit-logs"] as const,
}

export const managementQueries = {
  users: () =>
    queryOptions({
      queryKey: managementKeys.users,
      queryFn: async () =>
        (await apiFetch<{ users: Array<ManagedUser> }>("/api/users")).users,
    }),
  userAccess: (userId: number) =>
    queryOptions({
      queryKey: managementKeys.userAccess(userId),
      queryFn: () => apiFetch<UserAccess>(`/api/users/${userId}/permissions`),
    }),
  roles: () =>
    queryOptions({
      queryKey: managementKeys.roles,
      queryFn: async () =>
        (await apiFetch<{ roles: Array<Role> }>("/api/roles")).roles,
    }),
  catalog: () =>
    queryOptions({
      queryKey: managementKeys.catalog,
      queryFn: () => apiFetch<PermissionCatalog>("/api/permissions/catalog"),
      staleTime: Infinity,
    }),
  guidelines: () =>
    queryOptions({
      queryKey: managementKeys.guidelines,
      queryFn: async () =>
        (await apiFetch<{ guidelines: Array<Guideline> }>("/api/guidelines"))
          .guidelines,
    }),
  guideline: (guidelineId: number) =>
    queryOptions({
      queryKey: managementKeys.guideline(guidelineId),
      queryFn: () =>
        apiFetch<GuidelineDetails>(`/api/guidelines/${guidelineId}`),
      // Publishing goes on in the background...
      refetchInterval: ({ state }) =>
        state.data?.revisions.some((revision) => revision.publishing)
          ? 2000
          : false,
    }),
  outline: (revisionId: number) =>
    queryOptions({
      queryKey: managementKeys.outline(revisionId),
      queryFn: () =>
        apiFetch<GuidelineOutline>(
          `/api/guideline-revisions/${revisionId}/outline`
        ),
    }),
  auditLogs: () =>
    queryOptions({
      queryKey: managementKeys.auditLogs,
      queryFn: () => apiFetch<AuditLog>("/api/audit-logs"),
    }),
}

const json = (method: string, body?: unknown): RequestInit => ({
  method,
  body: body === undefined ? undefined : JSON.stringify(body),
})

export const createGuideline = (payload: GuidelinePayload) =>
  apiFetch("/api/guidelines", json("POST", payload))

export const updateGuideline = (
  guidelineId: number,
  payload: GuidelinePayload
) => apiFetch(`/api/guidelines/${guidelineId}`, json("PUT", payload))

export const deleteGuideline = (guidelineId: number) =>
  apiFetch<void>(`/api/guidelines/${guidelineId}`, json("DELETE"))

export const approveRevision = (revisionId: number) =>
  apiFetch<void>(
    `/api/guideline-revisions/${revisionId}/approval`,
    json("POST")
  )

export const reopenRevision = (revisionId: number) =>
  apiFetch<void>(
    `/api/guideline-revisions/${revisionId}/approval`,
    json("DELETE")
  )

export const publishRevision = (revisionId: number) =>
  apiFetch<void>(
    `/api/guideline-revisions/${revisionId}/publication`,
    json("POST")
  )

export const archiveRevision = (revisionId: number) =>
  apiFetch<void>(
    `/api/guideline-revisions/${revisionId}/publication`,
    json("DELETE")
  )

export const askGuidelines = (question: string) =>
  apiFetch<GuidelineAnswer>(
    "/api/guideline-questions",
    json("POST", { question })
  )

export const discardDraft = (revisionId: number) =>
  apiFetch<void>(`/api/guideline-revisions/${revisionId}`, json("DELETE"))

export const createRole = (payload: RolePayload) =>
  apiFetch<{ role: Role }>("/api/roles", json("POST", payload))

export const updateRole = (roleId: number, payload: RoleUpdatePayload) =>
  apiFetch<{ role: Role }>(`/api/roles/${roleId}`, json("PATCH", payload))

export const deleteRole = (roleId: number) =>
  apiFetch<void>(`/api/roles/${roleId}`, json("DELETE"))

export const setRolePermission = (roleId: number, payload: NodeGrantPayload) =>
  apiFetch(`/api/roles/${roleId}/permissions`, json("POST", payload))

export const deleteRolePermission = (roleId: number, nodeId: number) =>
  apiFetch<void>(`/api/roles/${roleId}/permissions/${nodeId}`, json("DELETE"))

export const attachRoleParent = (roleId: number, parentRoleId: number) =>
  apiFetch(
    `/api/roles/${roleId}/parents`,
    json("POST", { parent_role_id: parentRoleId })
  )

export const detachRoleParent = (roleId: number, linkId: number) =>
  apiFetch<void>(`/api/roles/${roleId}/parents/${linkId}`, json("DELETE"))

export const assignUserRole = (
  userId: number,
  payload: { role_id: number; expires_at: string | null }
) => apiFetch(`/api/users/${userId}/roles`, json("POST", payload))

export const removeUserRole = (userId: number, membershipId: number) =>
  apiFetch<void>(`/api/users/${userId}/roles/${membershipId}`, json("DELETE"))

export const setUserPermission = (userId: number, payload: NodeGrantPayload) =>
  apiFetch(`/api/users/${userId}/permissions`, json("POST", payload))

export const deleteUserPermission = (userId: number, nodeId: number) =>
  apiFetch<void>(`/api/users/${userId}/permissions/${nodeId}`, json("DELETE"))
