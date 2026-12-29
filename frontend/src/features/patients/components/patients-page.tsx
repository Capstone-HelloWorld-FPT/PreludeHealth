import { useDeferredValue, useState } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"
import {
  CircleCheckIcon,
  CircleDashedIcon,
  CircleDotIcon,
  PlusIcon,
  SearchIcon,
  SearchXIcon,
  UsersIcon,
} from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group"
import { Skeleton } from "@/components/ui/skeleton"
import {
  GroupNote,
  WorkPage,
  ageOf,
  errorMessage,
  formatBirthDate,
} from "@/features/home"
import type { Access } from "@/features/home"

import { openEpisode, patientQueries } from "../api/patients"
import type { Patient } from "../api/patients"
import { PatientDialog } from "./patient-dialog"

export function PatientsPage() {
  return (
    <WorkPage
      title="Người bệnh"
      needs={["patients.view", "patients.roadmaps.view"]}
    >
      {(access) => <Patients access={access} />}
    </WorkPage>
  )
}

/** Who still needs a doctor comes first. */
const groups = [
  {
    title: "Chờ bác sĩ",
    icon: CircleDashedIcon,
    color: "text-muted-foreground",
    has: (patient: Patient) => patient.episodes.length === 0,
  },
  {
    title: "Đang điều trị",
    icon: CircleDotIcon,
    color: "text-lagoon",
    has: (patient: Patient) => openEpisode(patient) !== undefined,
  },
  {
    title: "Đã kết thúc",
    icon: CircleCheckIcon,
    color: "text-cite",
    has: (patient: Patient) =>
      patient.episodes.length > 0 && !openEpisode(patient),
  },
]

function Patients({ access }: { access: Access }) {
  const [search, setSearch] = useState("")
  const query = useInfiniteQuery(
    patientQueries.list(useDeferredValue(search.trim()))
  )
  const [opened, setOpened] = useState<Patient | "new" | null>(null)
  const patients = query.data?.pages.flatMap((page) => page.patients) ?? []

  return (
    <section
      aria-label="Người bệnh"
      className="mt-6"
      aria-busy={query.isLoading}
    >
      <div className="flex items-center gap-2">
        <InputGroup className="h-10 flex-1">
          <InputGroupAddon>
            <SearchIcon aria-hidden />
          </InputGroupAddon>
          <InputGroupInput
            type="search"
            aria-label="Tìm người bệnh"
            placeholder="Tên hoặc số điện thoại"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
        </InputGroup>
        {access.nodes.includes("patients.create") && (
          <Button className="h-10" onClick={() => setOpened("new")}>
            <PlusIcon aria-hidden />
            <span>
              Thêm<span className="hidden sm:inline"> người bệnh</span>
            </span>
          </Button>
        )}
      </div>

      {query.isError ? (
        <GroupNote
          isAlert
          action={
            <Button
              variant="outline"
              size="sm"
              onClick={() => void query.refetch()}
            >
              Thử lại
            </Button>
          }
        >
          {errorMessage(query.error)}
        </GroupNote>
      ) : query.isLoading ? (
        <div className="mt-3 space-y-2" aria-hidden>
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </div>
      ) : (
        patients.length === 0 && (
          <EmptyState
            icon={search.trim() ? SearchXIcon : UsersIcon}
            title={
              search.trim() ? "Không tìm thấy kết quả" : "Chưa có người bệnh"
            }
          />
        )
      )}

      {groups.map(({ title, icon: Icon, color, has }) => {
        const members = patients.filter(has)
        return (
          members.length > 0 && (
            <div key={title} className="mt-3">
              <h2 className="flex h-9 items-center gap-2 rounded-lg bg-muted/70 px-3 text-sm font-medium">
                <Icon aria-hidden className={`size-4 ${color}`} />
                {title}
                <span className="font-normal text-muted-foreground tabular-nums">
                  {members.length}
                </span>
              </h2>
              <ul>
                {members.map((patient) => (
                  <li key={patient.id}>
                    <PatientRow
                      patient={patient}
                      onOpen={() => setOpened(patient)}
                    />
                  </li>
                ))}
              </ul>
            </div>
          )
        )
      })}
      {query.hasNextPage && (
        <Button
          variant="ghost"
          className="mt-2"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          Xem thêm
        </Button>
      )}

      {opened && (
        <PatientDialog
          // The list may have loaded newer details since.
          patient={
            opened === "new"
              ? null
              : (patients.find(({ id }) => id === opened.id) ?? opened)
          }
          nodes={access.nodes}
          onClose={() => setOpened(null)}
        />
      )}
    </section>
  )
}

function PatientRow({
  patient,
  onOpen,
}: {
  patient: Patient
  onOpen: () => void
}) {
  const { full_name, date_of_birth, phone } = patient
  const doctor = openEpisode(patient)?.doctor?.full_name

  return (
    <button
      type="button"
      className="flex h-12 w-full items-center gap-3 rounded-lg px-3 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50 sm:h-9"
      onClick={onOpen}
    >
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{full_name}</span>
        <span className="block truncate text-xs text-muted-foreground sm:hidden">
          {[phone, doctor].filter(Boolean).join(" · ")}
        </span>
      </span>
      {date_of_birth && (
        <span
          title={formatBirthDate(date_of_birth)}
          className="shrink-0 text-muted-foreground tabular-nums"
        >
          {ageOf(date_of_birth)} tuổi
        </span>
      )}
      <span className="hidden w-28 shrink-0 text-right text-muted-foreground tabular-nums sm:block">
        {phone}
      </span>
      <span className="hidden w-44 shrink-0 truncate text-right text-muted-foreground sm:block">
        {doctor}
      </span>
    </button>
  )
}
