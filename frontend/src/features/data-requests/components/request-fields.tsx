import { useId, useState } from "react"

import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Choice,
  Labelled,
  TextField,
  dataRequestKindLabels,
} from "@/features/home"
import type {
  DataRequest,
  DataRequestAbout,
  DataRequestKind,
} from "@/features/home"

import { partsOf } from "./parts"

export function useRequestFields(
  initial: { kind?: DataRequestKind; about?: DataRequestAbout } = {}
) {
  const [kind, setKind] = useState<DataRequestKind | "">(initial.kind ?? "")
  const [about, setAbout] = useState<DataRequestAbout | null>(
    initial.about ?? null
  )
  const [details, setDetails] = useState("")
  const kindId = useId()

  return (subject: DataRequest["subject"]) => {
    const parts = partsOf(subject)
    const aboutThisSubject = about && about in parts ? about : null
    return {
      chosen: { kind: kind || null, about: aboutThisSubject },
      body:
        kind && aboutThisSubject && details.trim()
          ? { subject, kind, about: aboutThisSubject, details }
          : null,
      fields: (
        <>
          <Labelled
            label="Cần phòng khám làm gì"
            htmlFor={kindId}
            error="Hãy chọn loại yêu cầu."
          >
            <NativeSelect
              id={kindId}
              required
              className="w-full"
              value={kind}
              onChange={(event) =>
                setKind(event.target.value as DataRequestKind)
              }
            >
              <NativeSelectOption value="" disabled>
                Chọn loại yêu cầu
              </NativeSelectOption>
              {Object.entries(dataRequestKindLabels).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          <Choice
            label="Yêu cầu về phần dữ liệu nào"
            required
            name="about"
            error="Hãy chọn một phần dữ liệu."
            options={parts}
            value={aboutThisSubject}
            onChange={setAbout}
          />
          <TextField
            label="Nội dung yêu cầu"
            required
            error="Hãy nhập nội dung yêu cầu."
            value={details}
            onChange={setDetails}
          />
        </>
      ),
    }
  }
}
