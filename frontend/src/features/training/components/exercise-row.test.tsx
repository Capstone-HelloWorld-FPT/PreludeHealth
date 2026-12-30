import { render, screen } from "@testing-library/react"
import { expect, it } from "vitest"

import { ExerciseRow } from "./exercise-row"

const citation = (passageId: number, isInForce: boolean) => ({
  passage_id: passageId,
  document_title: "A guideline",
  document_number: "1/QĐ",
  heading: `Section ${passageId}`,
  quote: "A quote",
  page: null,
  is_in_force: isInForce,
})

it("labels the citations whose document is no longer in force", () => {
  render(
    <ExerciseRow
      item={{
        id: "i",
        technique_id: "t",
        body_region: "",
        name: "Sitting",
        skill: "physical",
        group: "suitable",
        dose: null,
        frequency: null,
        stop_signs: null,
        safety_note: null,
        is_home: false,
        home_days: [],
        home_times_per_day: null,
        home_support: null,
        home_stop_when: null,
        is_locked: false,
        citations: [citation(1, true), citation(2, false)],
        is_doctor_added: false,
        is_self_checked: false,
        origin: "doctor",
      }}
    />
  )

  expect(screen.getAllByText("Nguồn hết hiệu lực")).toHaveLength(1)
})
