import { useState } from "react"
import type { ReactNode } from "react"

import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Fact,
  FormError,
  ageOf,
  formatBirthDate,
  useChange,
} from "@/features/home"

import { openEpisode } from "../api/patients"
import type { Patient, Sex } from "../api/patients"
import { BookForm } from "./book-form"
import { DetailsForm } from "./details-form"
import { DoctorForm } from "./doctor-form"
import { TherapyForm } from "./therapy-form"

type Step = "details" | "edit" | "doctor" | "book" | "therapy"

const titles: Record<Exclude<Step, "details">, string> = {
  edit: "Edit details",
  doctor: "Choose the main doctor",
  book: "Book a visit",
  therapy: "Book therapy",
}

const sexLabels: Record<Sex, string> = {
  male: "Male",
  female: "Female",
  intersex: "Intersex",
}

/**
 * One patient, and the next thing to do for them. Without a patient it registers
 * one, then goes on to their doctor and first visit.
 */
export function PatientDialog({
  patient: shown,
  nodes,
  onClose,
}: {
  patient: Patient | null
  nodes: Array<string>
  onClose: () => void
}) {
  const [step, setStep] = useState<Step>("details")
  // What the last change answered, until the list has loaded it too.
  const [changed, setChanged] = useState<Patient | null>(null)
  const patient = changed ?? shown
  const goOn = useChange({
    success: "The treatment goes on.",
    onDone: onClose,
  })

  const mayAssign = nodes.includes("appointments.staff.assign")
  const seesRecord =
    nodes.includes("patients.roadmaps.view") ||
    nodes.includes("patients.roadmaps.view_all")
  const mayBook =
    nodes.includes("appointments.manage") ||
    nodes.includes("patients.visits.manage")

  if (!patient) {
    return (
      <Frame title="New patient" onClose={onClose}>
        <DetailsForm
          onDone={(registered) => {
            setChanged(registered)
            if (mayAssign) setStep("doctor")
          }}
        />
      </Frame>
    )
  }

  const episode = openEpisode(patient)
  const books = episode && !episode.is_closing
  const back = () => setStep("details")
  const about = [
    patient.date_of_birth &&
      `${ageOf(patient.date_of_birth)} years · ${formatBirthDate(patient.date_of_birth)}`,
    patient.biological_sex && sexLabels[patient.biological_sex],
  ]
    .filter(Boolean)
    .join(" · ")

  if (step !== "details") {
    return (
      <Frame
        title={titles[step]}
        description={patient.full_name}
        onClose={onClose}
      >
        {step === "edit" && (
          <DetailsForm
            patient={patient}
            onDone={(saved) => {
              setChanged(saved)
              back()
            }}
          />
        )}
        {step === "doctor" && (
          <DoctorForm
            patient={patient}
            onDone={(treated) => {
              setChanged(treated)
              setStep(mayBook ? "book" : "details")
            }}
          />
        )}
        {step === "book" && <BookForm patient={patient} onDone={onClose} />}
        {step === "therapy" && episode && (
          <TherapyForm episodeId={episode.id} onDone={onClose} />
        )}
      </Frame>
    )
  }

  return (
    <Frame title={patient.full_name} description={about} onClose={onClose}>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3 text-sm">
        <Fact label="Phone">
          {patient.phone ? (
            <a className="hover:underline" href={`tel:${patient.phone}`}>
              {patient.phone}
            </a>
          ) : (
            "None"
          )}
        </Fact>
        <Fact label="Main doctor">
          {episode?.doctor?.full_name ?? "Nobody yet"}
        </Fact>
        <Fact label="Signs for treatment">
          {patient.contact_name ?? "The patient"}
        </Fact>
        <Fact label="Application">
          {!patient.uses_app
            ? "Doesn't use it"
            : patient.has_account
              ? "Uses it"
              : "Agreed, no account yet"}
        </Fact>
        {(episode?.is_closing || episode?.hospitalized_at) && (
          <Fact label="Treatment">
            {episode.is_closing ? "About to end" : "In hospital"}
          </Fact>
        )}
      </dl>
      <FormError error={goOn.error} />
      <DialogFooter>
        {nodes.includes("patients.update") && (
          <Button variant="outline" onClick={() => setStep("edit")}>
            Edit
          </Button>
        )}
        {episode && seesRecord && (
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <Link
                to="/patients/$patientId"
                params={{ patientId: patient.id }}
              />
            }
          >
            Open record
          </Button>
        )}
        {episode?.is_closing && nodes.includes("appointments.manage") && (
          <Button
            disabled={goOn.isPending}
            onClick={() =>
              goOn.mutate({
                method: "DELETE",
                path: `/api/episodes/${episode.id}/closure`,
              })
            }
          >
            They came back
          </Button>
        )}
        {books && nodes.includes("appointments.manage") && mayAssign && (
          <Button variant="outline" onClick={() => setStep("therapy")}>
            Book therapy
          </Button>
        )}
        {!episode && mayAssign && (
          <Button onClick={() => setStep("doctor")}>Choose a doctor</Button>
        )}
        {books && mayBook && (
          <Button onClick={() => setStep("book")}>Book a visit</Button>
        )}
      </DialogFooter>
    </Frame>
  )
}

function Frame({
  title,
  description,
  onClose,
  children,
}: {
  title: string
  description?: string
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}
