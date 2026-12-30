import { useEffect } from "react"
import {
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import {
  FormError,
  Loaded,
  WorkPage,
  ageOf,
  formatMoment,
  homeKeys,
  titled,
} from "@/features/home"
import type { Access } from "@/features/home"
import { patientQueries } from "@/features/patients"
import type { Patient } from "@/features/patients"

import { examinationQueries, seeExamination } from "../api/examinations"
import {
  DiagnosisSection,
  OutpatientSection,
  QuestionsSection,
  ScoresSection,
} from "./examination-sections"
import { useTreatingDoctor } from "./use-treating-doctor"

type Reader = { access: Access; accountId: number; examinationId: string }

export function ExaminationPage({
  patientId,
  examinationId,
}: {
  patientId: string
  examinationId: string
}) {
  return (
    <WorkPage
      title="Chi tiết lần khám"
      needs={["patients.roadmaps.view", "patients.roadmaps.view_all"]}
    >
      {(access, user) => (
        <Content
          patientId={patientId}
          examinationId={examinationId}
          access={access}
          accountId={user.id}
        />
      )}
    </WorkPage>
  )
}

function useMarkSeen(unseenId: string | undefined) {
  const queryClient = useQueryClient()
  const { mutate } = useMutation({
    mutationFn: seeExamination,
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: [...homeKeys.all, "examinations"],
      }),
  })
  useEffect(() => {
    if (unseenId) mutate(unseenId)
  }, [unseenId, mutate])
}

function Content({ patientId, ...reader }: Reader & { patientId: string }) {
  const patient = useQuery(patientQueries.detail(patientId))
  return (
    <div className="mt-6">
      <Button
        variant="ghost"
        size="sm"
        nativeButton={false}
        render={<Link to="/patients/$patientId" params={{ patientId }} />}
      >
        <ArrowLeftIcon aria-hidden />
        Quay lại hồ sơ
      </Button>
      <Loaded query={patient}>
        {(found) => <Found patient={found} {...reader} />}
      </Loaded>
    </div>
  )
}

function Found({
  patient,
  access,
  accountId,
  examinationId,
}: Reader & { patient: Patient }) {
  const { mayOpenPaper } = useTreatingDoctor(patient, access, accountId)
  const lists = useQueries({
    queries: patient.episodes.map(({ id }) => examinationQueries.list(id)),
  })
  const examination = lists
    .flatMap((list) => list.data?.examinations ?? [])
    .find((it) => it.id === examinationId)
  useMarkSeen(examination?.is_unseen ? examination.id : undefined)

  if (!examination) {
    if (lists.some((list) => list.isPending)) {
      return <Skeleton className="mt-4 h-40 w-full" />
    }
    const failed = lists.find((list) => list.isError)
    if (failed) return <FormError error={failed.error} />
    return <EmptyState title="Không tìm thấy lần khám này" />
  }
  return (
    <>
      <h2 className="mt-2 px-3 text-xl font-semibold">
        {patient.full_name}
        {patient.date_of_birth && `, ${ageOf(patient.date_of_birth)} tuổi`}
      </h2>
      <p className="px-3 text-sm text-muted-foreground">
        {titled(examination.recorded_by.full_name, "doctor")} khám lúc{" "}
        {formatMoment(examination.recorded_at)}
      </p>
      <DiagnosisSection examination={examination} />
      <ScoresSection examination={examination} />
      <OutpatientSection
        examination={examination}
        mayOpenPaper={mayOpenPaper}
      />
      <QuestionsSection examination={examination} />
    </>
  )
}
