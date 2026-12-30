import { render, screen } from "@testing-library/react"
import { expect, it } from "vitest"

import type { Patient } from "../api/patients"
import { PatientFacts } from "./patient-facts"

const episode: Patient["episodes"][number] = {
  id: "e",
  status: "admitted",
  admitted_at: "2026-11-12T02:00:00Z",
  closed_at: null,
  hospitalized_at: null,
  is_closing: false,
  doctor: { id: 2, full_name: "Khang Vũ" },
}

const patient: Patient = {
  id: "p",
  full_name: "An Trần",
  first_name: "An",
  middle_name: null,
  last_name: "Trần",
  date_of_birth: "1960-01-01",
  biological_sex: null,
  phone: null,
  contact_name: "Bình Trần",
  contact_kind: "relative",
  uses_app: false,
  has_account: false,
  episodes: [episode],
}

const decider = {
  kind: "representative" as const,
  name: "Chi Trần",
  relationship: "Con",
  phone: "0901234567",
  is_capacity_pending: false,
  may_consent_to_data: true,
}

const factOf = (label: string) =>
  screen.getByText(label, { selector: "dt" }).nextElementSibling

it.each<[Patient["episodes"], string]>([
  [[], "Chưa có bác sĩ chính"],
  [[{ ...episode, doctor: null }], "Chưa có bác sĩ chính"],
  [[episode], "Đang điều trị từ 12/11/2026"],
  [
    [{ ...episode, hospitalized_at: "2026-12-01T02:00:00Z" }],
    "Đang nằm viện, tạm ngưng tập",
  ],
  [[{ ...episode, is_closing: true }], "Sắp kết thúc điều trị"],
  [
    [
      {
        ...episode,
        status: "discharged",
        closed_at: "2026-12-05T02:00:00Z",
      },
    ],
    "Đã kết thúc điều trị ngày 05/12/2026",
  ],
])("says where the treatment stands: %#", (episodes, status) => {
  render(<PatientFacts patient={{ ...patient, episodes }} />)

  expect(factOf("Tình trạng")).toHaveTextContent(status)
})

it("tells the reception when they come and whom to reach", () => {
  render(
    <PatientFacts
      patient={patient}
      detail={{
        ...patient,
        decision_maker: decider,
        appointments: {
          next: {
            kind: "follow_up",
            starts_at: "2099-01-05T07:30:00Z",
            staff: { id: 2, full_name: "Khang Vũ" },
          },
          last: null,
        },
      }}
    />
  )

  expect(factOf("Lịch hẹn sắp tới")).toHaveTextContent(
    "Tái khám, 14:30 ngày 05/01/2099, Bác sĩ Khang Vũ"
  )
  expect(factOf("Lần đến gần nhất")).toHaveTextContent("Chưa đến lần nào")
  expect(factOf("Người quyết định điều trị")).toHaveTextContent(
    "Chi Trần (người đại diện)Quan hệ: Con0901234567"
  )
  expect(factOf("Người liên hệ")).toHaveTextContent("Bình Trần (người nhà)")
})

it("says nothing of appointments to somebody who wasn't sent them", () => {
  render(
    <PatientFacts
      patient={patient}
      detail={{
        ...patient,
        decision_maker: {
          ...decider,
          kind: "temporary_signer",
          name: "Bình Trần",
        },
      }}
    />
  )

  expect(screen.queryByText("Lịch hẹn sắp tới")).not.toBeInTheDocument()
  expect(screen.queryByText("Lần đến gần nhất")).not.toBeInTheDocument()
  expect(screen.queryByText("Người liên hệ")).not.toBeInTheDocument()
})
