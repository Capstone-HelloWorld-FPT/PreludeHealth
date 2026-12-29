import { useState } from "react"
import type { ReactNode } from "react"

import { EmptyState } from "@/components/empty-state"

import { useTasks } from "../hooks/use-tasks"
import type { Access } from "../types"
import { AskBar } from "./ask-bar"
import { BookingList } from "./booking-list"
import { PatientHome } from "./patient-home"
import { TaskList } from "./tasks/task-list"
import { WorkPage } from "./work-page"

export function HomePage({ patientSection }: { patientSection?: ReactNode }) {
  return (
    <WorkPage>
      {(access, user) =>
        access.nodes.some((node) => node !== "guidelines.ask") ? (
          <StaffHome key={user.id} access={access} accountId={user.id} />
        ) : (
          <PatientHome asks={access.nodes.includes("guidelines.ask")}>
            {patientSection}
          </PatientHome>
        )
      }
    </WorkPage>
  )
}

/** What the account's permissions let it do. Clinics name their own roles, so nothing here depends on one. */
function StaffHome({
  access,
  accountId,
}: {
  access: Access
  accountId: number
}) {
  const { nodes } = access
  const [showsLogged, setShowsLogged] = useState(false)
  const tasks = useTasks(access, accountId, showsLogged)
  const isReception = nodes.includes("appointments.manage")
  const seesEverybody =
    isReception || nodes.includes("appointments.covers.assign")
  const seesVisits = seesEverybody || nodes.includes("patients.visits.manage")
  const seesSessions = isReception || nodes.includes("patients.roadmaps.view")
  const asks = nodes.includes("guidelines.ask")
  const hasDay = seesVisits || seesSessions

  const waiting = tasks.hasLists && (
    <TaskList tasks={tasks} onShowLogged={() => setShowsLogged(true)} />
  )

  return (
    <>
      {asks && <AskBar />}
      {!asks && !tasks.hasLists && !hasDay && (
        <div className="mt-8">
          <EmptyState title="Chọn một mục ở thanh điều hướng phía trên" />
        </div>
      )}
      {/* The reception checks people in all day long. */}
      {!isReception && waiting}
      {hasDay && (
        <BookingList
          seesVisits={seesVisits}
          seesSessions={seesSessions}
          seesEverybody={seesEverybody}
          checksIn={isReception}
          examinerId={
            nodes.includes("patients.visits.manage") ? accountId : undefined
          }
          therapistId={
            nodes.includes("patients.therapy_sessions.record")
              ? accountId
              : undefined
          }
        />
      )}
      {isReception && waiting}
    </>
  )
}
