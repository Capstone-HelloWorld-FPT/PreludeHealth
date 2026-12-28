import { useState } from "react"
import { HeartPulseIcon, PhoneIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

import { useChange } from "../api/home"
import { symptomLabels, urgentSymptoms } from "../labels"
import type { Symptom, UnwellAlert } from "../types"
import { FormError, TextField } from "./tasks/parts"

/** Reports that the patient feels unwell, which stops their exercises. */
export function ReportButton({ episodeId }: { episodeId: string }) {
  const [isOpen, setIsOpen] = useState(false)
  return (
    <>
      <Button variant="destructive" size="sm" onClick={() => setIsOpen(true)}>
        <HeartPulseIcon aria-hidden />
        Feeling unwell
      </Button>
      {isOpen && (
        <ReportDialog episodeId={episodeId} onClose={() => setIsOpen(false)} />
      )}
    </>
  )
}

/** The application never calls anybody itself. */
export function CallEmergency() {
  return (
    <Alert variant="destructive">
      <PhoneIcon aria-hidden />
      <AlertTitle>
        <a href="tel:113" className="underline">
          Call 113 now
        </a>
      </AlertTitle>
      <AlertDescription>
        This may be an emergency. 115 also works. Don&apos;t wait for the clinic
        to answer.
      </AlertDescription>
    </Alert>
  )
}

function ReportDialog({
  episodeId,
  onClose,
}: {
  episodeId: string
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [symptoms, setSymptoms] = useState<Array<Symptom>>([])
  const [note, setNote] = useState("")
  const [sent, setSent] = useState<UnwellAlert | null>(null)
  const send = useChange<{ alert: UnwellAlert }>({
    onDone: ({ alert }) => setSent(alert),
  })
  const isUrgent = symptoms.some((it) => urgentSymptoms.includes(it))

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">
            {sent ? "The clinic knows" : "What is wrong?"}
          </DialogTitle>
          <DialogDescription>
            {sent
              ? "Don't exercise until the main doctor says it is safe again."
              : "Stop exercising, and choose everything that fits."}
          </DialogDescription>
        </DialogHeader>
        {(isUrgent || sent?.level === "urgent") && <CallEmergency />}
        {sent ? (
          <DialogFooter>
            <Button onClick={onClose}>Close</Button>
          </DialogFooter>
        ) : (
          <form
            className="space-y-4"
            onSubmit={(event) => {
              event.preventDefault()
              send.mutate({
                method: "POST",
                path: `/api/episodes/${episodeId}/alerts`,
                body: {
                  client_key: clientKey,
                  symptoms,
                  note: note.trim() || undefined,
                },
              })
            }}
          >
            <ul>
              {(Object.keys(symptomLabels) as Array<Symptom>).map((symptom) => (
                <li key={symptom}>
                  <label className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-2 hover:bg-muted/50">
                    <Checkbox
                      checked={symptoms.includes(symptom)}
                      onCheckedChange={(isChecked) =>
                        setSymptoms(
                          isChecked
                            ? [...symptoms, symptom]
                            : symptoms.filter((it) => it !== symptom)
                        )
                      }
                    />
                    {symptomLabels[symptom]}
                  </label>
                </li>
              ))}
            </ul>
            <TextField
              label="Anything else? (optional)"
              value={note}
              onChange={setNote}
            />
            <FormError error={send.error} />
            <DialogFooter>
              <Button
                type="submit"
                variant="destructive"
                disabled={send.isPending || symptoms.length === 0}
              >
                Tell the clinic
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
