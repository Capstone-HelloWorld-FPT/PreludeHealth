import { useQuery } from "@tanstack/react-query"
import type { UseQueryResult } from "@tanstack/react-query"

import { homeQueries } from "../api/home"
import type { Access, DataBreach, Task } from "../types"

/** The next legal deadline of a leak, or null once everybody was told. */
export function nextDeadline(breach: DataBreach) {
  const open = [
    breach.attack_reported_at ? null : breach.attack_due_at,
    breach.authority_notified_at && breach.patients_notified_at
      ? null
      : breach.authority_due_at,
  ].filter((due) => due !== null)
  return open.sort((a, b) => Date.parse(a) - Date.parse(b)).at(0) ?? null
}

/**
 * What waits for this account, by what it may do: patients who feel unwell first,
 * then leaks, which have legal deadlines, then the oldest.
 *
 * `showsLogged` is false until a super admin asks for the lists that the API
 * logs each time they are opened.
 */
export function useTasks(
  access: Access,
  accountId: number,
  showsLogged: boolean
) {
  const may = (...nodes: Array<string>) =>
    nodes.some((node) => access.nodes.includes(node))
  const logged = access.isSuperAdmin
    ? {
        enabled: showsLogged,
        refetchInterval: false as const,
        staleTime: Infinity,
      }
    : {}

  const mayAssignStaff = may("appointments.staff.assign")
  const decidesChanges = may("patients.doctor_changes.decide")
  const writesHandovers =
    may("patients.handovers.write") &&
    may("patients.roadmaps.view", "appointments.staff.assign")

  const maySee = {
    alerts: may("patients.roadmaps.view", "patients.roadmaps.view_all"),
    breaches: may("data_breaches.manage", "data_breaches.conclude"),
    calls: may("appointments.manage"),
    orders:
      mayAssignStaff ||
      (may("patients.therapy_orders.manage") && may("patients.roadmaps.view")),
    assessments:
      may("patients.therapy_sessions.record") && may("patients.roadmaps.view"),
    proposals: may("patients.proposals.decide"),
    changes: decidesChanges || writesHandovers,
    waiting: may("patients.roadmaps.approve"),
    closures: may("patients.closures.decide"),
    clinicConsents: may("patients.treatment_consents.decide"),
    complaints: may(
      "complaints.clinical.answer",
      "complaints.head.answer",
      "complaints.manage"
    ),
    dataRequests: may(
      "data_requests.receive",
      "data_requests.manage",
      "data_requests.clinical.answer",
      "patients.roadmaps.approve"
    ),
  }

  const breaches = useQuery({
    ...homeQueries.breaches(),
    enabled: maySee.breaches,
  })
  // Never hidden, also not from a super admin.
  const alerts = useQuery({ ...homeQueries.alerts(), enabled: maySee.alerts })
  const calls = useQuery({ ...homeQueries.calls(), enabled: maySee.calls })
  const waiting = useQuery({
    ...homeQueries.waitingDecisions(),
    enabled: maySee.waiting,
  })
  const loggedOptions = (isAllowed: boolean) => ({
    ...logged,
    enabled: isAllowed && (logged.enabled ?? true),
  })
  const orders = useQuery({
    ...homeQueries.orders(),
    ...loggedOptions(maySee.orders),
  })
  const assigned = useQuery({
    ...homeQueries.assignedOrders(),
    ...loggedOptions(maySee.assessments),
  })
  const proposals = useQuery({
    ...homeQueries.proposals(),
    ...loggedOptions(maySee.proposals),
  })
  const changes = useQuery({
    ...homeQueries.doctorChanges(),
    ...loggedOptions(maySee.changes),
  })
  const closures = useQuery({
    ...homeQueries.closures(),
    ...loggedOptions(maySee.closures),
  })
  const clinicConsents = useQuery({
    ...homeQueries.waitingClinicConsents(),
    ...loggedOptions(maySee.clinicConsents),
  })
  const complaints = useQuery({
    ...homeQueries.openComplaints(),
    ...loggedOptions(maySee.complaints),
  })
  const dataRequests = useQuery({
    ...homeQueries.openDataRequests(),
    ...loggedOptions(maySee.dataRequests),
  })

  const tasks: Array<Task> = []
  for (const item of calls.data ?? []) {
    tasks.push({ kind: "call", id: item.id, since: item.created_at, item })
  }
  // The clinic's setting says which side assigns therapists. The other one is refused.
  const assigns =
    orders.data?.assigned_by === "main_doctor"
      ? may("patients.therapy_orders.manage")
      : mayAssignStaff
  for (const item of (assigns && orders.data?.orders) || []) {
    tasks.push({ kind: "order", id: item.id, since: item.created_at, item })
  }
  for (const item of assigned.data ?? []) {
    if (item.kind !== "assessment" || item.therapist?.id !== accountId) continue
    tasks.push({
      kind: "assessment",
      id: item.id,
      since: item.created_at,
      item,
    })
  }
  for (const item of proposals.data ?? []) {
    // A therapist's own proposals wait for somebody else.
    if (item.sent_by.id === accountId) continue
    tasks.push({ kind: "proposal", id: item.id, since: item.created_at, item })
  }
  for (const item of changes.data ?? []) {
    const { id, created_at: since } = item
    if (writesHandovers && item.from.id === accountId && !item.has_handover) {
      tasks.push({ kind: "handover", id, since, item })
    } else if (decidesChanges) {
      tasks.push({ kind: "doctor_change", id, since, item })
    }
  }
  for (const item of closures.data ?? []) {
    const since = item.due_on ?? item.requested_at
    tasks.push({ kind: "closure", id: item.id, since, item })
  }
  for (const item of waiting.data?.roadmap_drafts ?? []) {
    tasks.push({ kind: "draft", id: item.id, since: item.created_at, item })
  }
  for (const item of waiting.data?.clinical_stages ?? []) {
    const { examination_id: id, proposed_at: since } = item
    tasks.push({ kind: "stage", id, since, item })
  }
  for (const item of waiting.data?.time_stages ?? []) {
    const { examination_id: id, proposed_at: since } = item
    tasks.push({ kind: "time_stage", id, since, item })
  }
  for (const item of clinicConsents.data ?? []) {
    const { roadmap_version_id: id, approved_at: since } = item
    tasks.push({ kind: "clinic_consent", id, since, item })
  }
  for (const item of complaints.data ?? []) {
    if (!item.actions.includes("answer")) continue
    const since = item.received_on
    tasks.push({ kind: "complaint", id: item.id, since, item })
  }
  for (const item of dataRequests.data ?? []) {
    if (!item.actions.includes("answer")) continue
    const since = item.received_on
    tasks.push({ kind: "data_request", id: item.id, since, item })
  }
  tasks.sort((a, b) => Date.parse(a.since) - Date.parse(b.since))

  const leaks = (breaches.data ?? [])
    .filter((breach) => !breach.resolved_at)
    .map((item): Task => ({
      kind: "breach",
      id: item.id,
      since: item.detected_at,
      item,
    }))
    .sort((a, b) => Date.parse(a.since) - Date.parse(b.since))

  // The API has the urgent ones first.
  const unwell = (alerts.data ?? []).map((item): Task => ({
    kind: "alert",
    id: item.id,
    since: item.reported_at,
    item,
  }))

  const lists: Array<[string, UseQueryResult]> = [
    ["cảnh báo sức khỏe", alerts],
    ["vụ lộ dữ liệu", breaches],
    ["cuộc gọi cần thực hiện", calls],
    ["chỉ định tập", orders],
    ["lượng giá cần làm", assigned],
    ["đề nghị", proposals],
    ["yêu cầu đổi bác sĩ", changes],
    ["yêu cầu đóng đợt điều trị", closures],
    ["lộ trình và giai đoạn", waiting],
    ["khiếu nại", complaints],
    ["việc điều trị cần quyết", clinicConsents],
    ["yêu cầu về dữ liệu", dataRequests],
  ]
  const failed = lists.filter(([, query]) => query.isError)

  return {
    tasks: [...unwell, ...leaks, ...tasks],
    /** Whether anything could ever wait for this account. */
    hasLists: Object.values(maySee).some(Boolean),
    isLoading: lists.some(([, query]) => query.isLoading),
    failed: failed.map(([name]) => name),
    retry: () => failed.forEach(([, query]) => void query.refetch()),
    /** Whether lists are left out because opening them is logged. */
    hidesLogged:
      access.isSuperAdmin &&
      !showsLogged &&
      (maySee.orders ||
        maySee.assessments ||
        maySee.proposals ||
        maySee.changes ||
        maySee.closures ||
        maySee.clinicConsents ||
        maySee.complaints ||
        maySee.dataRequests),
  }
}

export type Tasks = ReturnType<typeof useTasks>
