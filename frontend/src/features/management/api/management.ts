import { queryOptions } from "@tanstack/react-query"

import { apiError, apiFetch, authFetch } from "@/features/auth"

import type {
  AuditLog,
  DocumentPageText,
  Guideline,
  GuidelineDetails,
  GuidelineOutline,
  ManagedUser,
  NodeGrantPayload,
  PageRange,
  PdfDocument,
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
  documents: ["management", "documents"] as const,
  document: (documentId: number) =>
    ["management", "documents", documentId] as const,
  documentPages: (documentId: number) =>
    ["management", "documents", documentId, "pages"] as const,
  // Outside "management": a mutation needn't download the PDF again.
  documentFile: (documentId: number) => ["document-file", documentId] as const,
  auditLogs: ["management", "audit-logs"] as const,
}

export type ClinicRole = {
  /** Null when they aren't a doctor. */
  max_patients: number | null
  /** Since when a doctor practises rehabilitation; needed to stand in for a department head. */
  practising_since: string | null
  license_expires_on: string | null
  skills: Array<"physical" | "occupational" | "speech">
}

/** A stretch of every week that somebody practises. Weekdays go from 1, Monday, to 7, Sunday. */
export type PracticeHours = {
  place: "clinic" | "elsewhere"
  weekday: number
  starts_at: string
  ends_at: string
}

export type PracticeDetails = {
  employment: "permanent" | "collaborator"
  license_no: string
  scope: string
  practising_since: string | null
  license_expires_on: string | null
  other_workplace: string | null
  hours: Array<PracticeHours>
}

export type PracticeRegistration = PracticeDetails & {
  version_no: number
  completed_on: string | null
  created_at: string
}

/** Something the clinic hasn't told the health authority yet. */
export type PracticeReport = {
  id: string
  staff: { id: number; full_name: string }
  kind: "joined" | "changed" | "left"
  /** Null while the clinic hasn't set the days for a change of hours. */
  due_on: string | null
  created_at: string
}

/** One time somebody broke the terms of use. */
export type Violation = {
  id: string
  category: "terms" | "unshared_data" | "others_account"
  outcome: "warned" | "locked"
  reason: string
  evidence: string
  created_at: string
  /** Whether the email about the lock was sent. */
  is_emailed: boolean
  unlock_ground: "complaint_upheld" | "promised" | null
  unlock_note: string | null
  unlocked_at: string | null
}

export const managementQueries = {
  users: () =>
    queryOptions({
      queryKey: managementKeys.users,
      queryFn: async () =>
        (await apiFetch<{ accounts: Array<ManagedUser> }>("/api/accounts"))
          .accounts,
    }),
  userAccess: (userId: number) =>
    queryOptions({
      queryKey: managementKeys.userAccess(userId),
      queryFn: () =>
        apiFetch<UserAccess>(`/api/accounts/${userId}/permissions`),
    }),
  clinicRole: (userId: number) =>
    queryOptions({
      queryKey: [...managementKeys.userAccess(userId), "clinic-role"],
      queryFn: () =>
        apiFetch<ClinicRole>(`/api/accounts/${userId}/clinic-role`),
      // Refused to whoever may only look.
      retry: false,
    }),
  /** Newest first. */
  practiceRegistrations: (userId: number) =>
    queryOptions({
      queryKey: [...managementKeys.userAccess(userId), "practice"],
      queryFn: async () =>
        (
          await apiFetch<{
            practice_registrations: Array<PracticeRegistration>
          }>(`/api/accounts/${userId}/practice-registration`)
        ).practice_registrations,
    }),
  /** Newest first. */
  violations: (userId: number) =>
    queryOptions({
      queryKey: [...managementKeys.all, "violations", userId],
      queryFn: async () =>
        (
          await apiFetch<{ violations: Array<Violation> }>(
            `/api/accounts/${userId}/violations`
          )
        ).violations,
      // Refused to whoever may only look.
      retry: false,
    }),
  practiceReports: () =>
    queryOptions({
      queryKey: [...managementKeys.all, "practice-reports"],
      queryFn: async () =>
        (
          await apiFetch<{ practice_reports: Array<PracticeReport> }>(
            "/api/practice-reports"
          )
        ).practice_reports,
      // Refused to whoever may only look.
      retry: false,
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
  documents: () =>
    queryOptions({
      queryKey: managementKeys.documents,
      queryFn: async () =>
        (await apiFetch<{ documents: Array<PdfDocument> }>("/api/documents"))
          .documents,
      refetchInterval: ({ state }) =>
        state.data?.some(({ status }) => status === "processing")
          ? 10_000
          : false,
    }),
  document: (documentId: number) =>
    queryOptions({
      queryKey: managementKeys.document(documentId),
      queryFn: async () =>
        (
          await apiFetch<{ document: PdfDocument }>(
            `/api/documents/${documentId}`
          )
        ).document,
      refetchInterval: ({ state }) =>
        state.data?.status === "processing" ? 10_000 : false,
    }),
  documentPages: (documentId: number) =>
    queryOptions({
      queryKey: managementKeys.documentPages(documentId),
      queryFn: async () =>
        (
          await apiFetch<{ pages: Array<DocumentPageText> }>(
            `/api/documents/${documentId}/pages`
          )
        ).pages,
    }),
  documentFile: (documentId: number) =>
    queryOptions({
      queryKey: managementKeys.documentFile(documentId),
      queryFn: async () => {
        const response = await authFetch(`/api/documents/${documentId}/file`)
        if (!response.ok) throw await apiError(response)
        return response.blob()
      },
      staleTime: Infinity,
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

export async function uploadDocument(file: File) {
  const form = new FormData()
  form.set("file", file)
  // Not apiFetch, which sends JSON: the browser sets the form's own type.
  const response = await authFetch("/api/documents", {
    method: "POST",
    body: form,
  })
  if (!response.ok) throw await apiError(response)
  return ((await response.json()) as { document: PdfDocument }).document
}

export const processDocument = (documentId: number, range: PageRange) =>
  apiFetch<void>(`/api/documents/${documentId}/processing`, json("POST", range))

export const requestRevisionChanges = (revisionId: number, note: string) =>
  apiFetch<void>(
    `/api/guideline-revisions/${revisionId}/change-requests`,
    json("POST", { note })
  )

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

export type StaffName = {
  first_name: string
  middle_name: string
  last_name: string
}

export type StaffPayload = StaffName & { email: string }

export const createStaff = (payload: StaffPayload) =>
  apiFetch("/api/accounts", json("POST", payload))

export const renameUser = (userId: number, payload: StaffName) =>
  apiFetch(`/api/accounts/${userId}`, json("PATCH", payload))

/** The first password's link while they await activation, or else one for a new password. */
export const sendPasswordLink = (userId: number) =>
  apiFetch<void>(`/api/accounts/${userId}/password-links`, json("POST"))

export const setWorkLock = (userId: number, isLocked: boolean) =>
  apiFetch<void>(
    `/api/accounts/${userId}/work-lock`,
    json(isLocked ? "PUT" : "DELETE")
  )

export const recordViolation = (
  userId: number,
  payload: Pick<Violation, "category" | "reason" | "evidence"> & {
    client_key: string
  }
) => apiFetch(`/api/accounts/${userId}/violations`, json("POST", payload))

export const unlockAccount = (
  userId: number,
  violationId: string,
  payload: { ground: string; note: string }
) =>
  apiFetch(
    `/api/accounts/${userId}/violations/${violationId}/unlock`,
    json("PUT", payload)
  )

export const setClinicRole = (userId: number, payload: ClinicRole) =>
  apiFetch(`/api/accounts/${userId}/clinic-role`, json("PUT", payload))

export const registerPractice = (userId: number, payload: PracticeDetails) =>
  apiFetch(
    `/api/accounts/${userId}/practice-registration`,
    json("PUT", payload)
  )

export const completePractice = (
  userId: number,
  payload: { version_no: number; completed_on: string }
) =>
  apiFetch(
    `/api/accounts/${userId}/practice-registration/completion`,
    json("PUT", payload)
  )

export const sendPracticeReport = (reportId: string, reportedOn: string) =>
  apiFetch<void>(
    `/api/practice-reports/${reportId}`,
    json("PUT", { reported_on: reportedOn })
  )

export async function downloadPractice() {
  // A plain link can't carry the access token.
  const response = await authFetch("/api/practice-registrations/export")
  if (!response.ok) throw await apiError(response)
  const link = document.createElement("a")
  link.href = URL.createObjectURL(await response.blob())
  link.download = "danh-sach-hanh-nghe.csv"
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
}

export const assignUserRole = (
  userId: number,
  payload: { role_id: number; expires_at?: string }
) => apiFetch(`/api/accounts/${userId}/roles`, json("POST", payload))

export const removeUserRole = (userId: number, membershipId: number) =>
  apiFetch<void>(
    `/api/accounts/${userId}/roles/${membershipId}`,
    json("DELETE")
  )

export const setUserPermission = (userId: number, payload: NodeGrantPayload) =>
  apiFetch(`/api/accounts/${userId}/permissions`, json("POST", payload))

export const deleteUserPermission = (userId: number, nodeId: number) =>
  apiFetch<void>(
    `/api/accounts/${userId}/permissions/${nodeId}`,
    json("DELETE")
  )
