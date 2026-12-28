import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { PatientsPage } from "./patients-page"

const LIST = "GET /api/patients?limit=50"
const doctor = { id: 5, full_name: "Doctor Five" }

const patient = (id: string, name: string, episodes: Array<unknown> = []) => ({
  id,
  full_name: name,
  first_name: name,
  middle_name: null,
  last_name: "",
  date_of_birth: "1960-01-31",
  biological_sex: "male",
  phone: "0900000001",
  contact_name: null,
  uses_app: false,
  has_account: false,
  episodes,
})
const treated = [
  { id: "e", status: "admitted", admitted_at: "2026-01-01", doctor },
]

function open(
  permissions: Array<string>,
  replies: Parameters<typeof stubApi>[0] = {}
) {
  const api = stubApi({
    "GET /api/auth/me": {
      body: {
        account: {
          id: 7,
          first_name: "Test",
          full_name: "Test User",
          email: "user@example.test",
          email_verified_at: "2026-01-01T00:00:00Z",
        },
      },
    },
    "GET /api/me/roles": {
      body: {
        permissions: permissions.map((node) => ({
          node,
          allowed: true,
          source: { type: "role" },
        })),
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    [LIST]: {
      body: {
        patients: [
          patient("a", "First Patient"),
          patient("b", "Treated Patient", treated),
        ],
        next_cursor: null,
      },
    },
    ...replies,
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: PatientsPage }),
    history: createMemoryHistory(),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

it("registers a patient, then goes on to their doctor and first visit", async () => {
  const registered = patient("c", "Third Patient")
  const slot = {
    staff: doctor,
    shift_id: "s",
    starts_at: "2026-01-02T01:00:00Z",
    ends_at: "2026-01-02T01:30:00Z",
  }
  const api = open(
    [
      "patients.view",
      "patients.create",
      "appointments.staff.assign",
      "appointments.manage",
    ],
    {
      "POST /api/patients": { status: 201, body: { patient: registered } },
      "GET /api/doctors": {
        body: {
          doctors: [
            { ...doctor, patients: 1, max_patients: 2, is_working: true },
            {
              id: 6,
              full_name: "Full Doctor",
              patients: 2,
              max_patients: 2,
              is_working: true,
            },
          ],
        },
      },
      "POST /api/patients/c/episodes": {
        status: 201,
        body: { patient: { ...registered, episodes: treated } },
      },
      [`GET /api/free-slots?date=${clinicToday()}&staff_id=5`]: {
        body: { slots: [slot] },
      },
      "POST /api/visits": { status: 201 },
    }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: /^New/ }))
  const dialog = within(await screen.findByRole("dialog"))
  await user.type(dialog.getByLabelText("Last name"), "Patient")
  await user.type(dialog.getByLabelText("First name"), "Third")
  await user.type(dialog.getByLabelText("Date of birth"), "1960-01-31")
  await user.selectOptions(dialog.getByLabelText("Sex"), "male")
  await user.click(dialog.getByRole("button", { name: "Register" }))

  expect(await dialog.findByRole("radio", { name: /Full/ })).toBeDisabled()
  await user.click(dialog.getByRole("radio", { name: /Doctor Five/ }))
  await user.type(dialog.getByLabelText(/^Diagnosis code/), "i63")
  await user.click(dialog.getByRole("button", { name: "Start treatment" }))

  await user.click(await dialog.findByRole("button", { name: "08:00" }))
  await user.click(dialog.getByRole("button", { name: "Book" }))

  const sent = (route: string) =>
    api.requests.find((request) => request.route === route)?.body
  await expect
    .poll(() => sent("POST /api/visits"))
    .toMatchObject({
      patient_id: "c",
      episode_id: "e",
      kind: "first",
      shift_id: "s",
      starts_at: slot.starts_at,
    })
  expect(sent("POST /api/patients")).toMatchObject({
    first_name: "Third",
    phone: null,
    uses_app: false,
  })
  expect(sent("POST /api/patients/c/episodes")).toMatchObject({
    doctor_id: 5,
    condition_code: "I63",
  })
})

it("asks for a relative's name when the patient is a child", async () => {
  open(["patients.view", "patients.create"])
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: /^New/ }))
  expect(screen.queryByLabelText("Relative's name")).not.toBeInTheDocument()
  await user.type(screen.getByLabelText("Date of birth"), clinicToday())
  expect(screen.getByLabelText("Relative's name")).toBeRequired()
})

it("groups patients, and shows a therapist nothing to change", async () => {
  open(["patients.roadmaps.view"])
  expect(
    await screen.findByRole("heading", { name: /Waiting for a doctor/ })
  ).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: /^New/ })).toBeNull()
  await userEvent.click(screen.getByRole("button", { name: /^Treated/ }))
  const dialog = within(await screen.findByRole("dialog"))
  expect(dialog.getByText("Doctor Five")).toBeInTheDocument()
  expect(dialog.queryByRole("button", { name: /Edit|Book|Choose/ })).toBeNull()
})
