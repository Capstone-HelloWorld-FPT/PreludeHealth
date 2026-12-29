import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { CallEmergency } from "@/components/call-emergency"
import { Button } from "@/components/ui/button"
import type { Symptom } from "@/features/home"

import { reportEmergencySign } from "../api/chat"

export function EmergencyNotice({
  symptoms,
  patientId,
}: {
  symptoms: Array<Symptom>
  patientId?: string
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [aboutId, setAboutId] = useState(patientId)
  const report = useQuery({
    queryKey: ["chat", "emergency-sign", clientKey, aboutId, symptoms],
    queryFn: () =>
      reportEmergencySign({
        client_key: clientKey,
        symptoms,
        patient_id: aboutId,
      }),
    staleTime: Infinity,
    retry: false,
    networkMode: "always",
  })
  const outcome = report.data?.alert

  return (
    <div className="space-y-2">
      <CallEmergency />
      {report.isError && (
        <div role="alert" className="space-y-2 text-sm">
          <p>Phòng khám chưa nhận được. Hãy gọi 113 và gọi phòng khám.</p>
          <Button
            size="sm"
            variant="outline"
            disabled={report.isFetching}
            onClick={() => void report.refetch()}
          >
            Gửi lại
          </Button>
        </div>
      )}
      {outcome === "sent" && (
        <p role="status" className="text-sm">
          Phòng khám đã nhận được báo cấp cứu.
        </p>
      )}
      {outcome === "no_episode" && (
        <p role="status" className="text-sm">
          Chưa có đợt điều trị đang mở nên phòng khám chưa nhận được cảnh báo.
          Hãy gọi phòng khám.
        </p>
      )}
      {outcome === "choose_patient" && (
        <div className="space-y-2 text-sm">
          <p>Bạn đang nói về ai?</p>
          <div className="flex flex-wrap gap-2">
            {report.data?.patients.map((patient) => (
              <Button
                key={patient.id}
                size="sm"
                variant="outline"
                onClick={() => setAboutId(patient.id)}
              >
                {patient.full_name}
              </Button>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}
