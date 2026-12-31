import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { PracticeSection } from "./practice-registration"

const PATH = "/api/accounts/7/practice-registration"

const monday = {
  place: "clinic",
  weekday: 1,
  starts_at: "07:30",
  ends_at: "11:30",
}

const registration = {
  version_no: 2,
  employment: "collaborator",
  license_no: "001",
  scope: "Phục hồi chức năng",
  practising_since: null,
  license_expires_on: null,
  other_workplace: null,
  hours: [monday, { ...monday, weekday: 3 }],
  completed_on: null,
  created_at: "2026-01-01T00:00:00Z",
}

it("sends one entry for each weekday, and shows the API's reason", async () => {
  const api = stubApi({
    [`GET ${PATH}`]: { body: { practice_registrations: [registration] } },
    [`PUT ${PATH}`]: {
      status: 422,
      body: { errors: [{ location: "body.hours", message: "Trùng giờ." }] },
    },
  })
  renderWithClient(<PracticeSection userId={7} />)
  expect(await screen.findByText("T2, T4: 07:30-11:30")).toBeInTheDocument()

  await userEvent.click(
    screen.getByRole("button", { name: "Thay đổi đăng ký" })
  )
  const hours = screen.getByRole("group", { name: "Giờ hành nghề 1" })
  await userEvent.click(within(hours).getByRole("checkbox", { name: "T6" }))
  await userEvent.click(screen.getByRole("button", { name: "Lưu đăng ký" }))

  expect(await screen.findByText("Trùng giờ.")).toBeInTheDocument()
  expect(api.requests.at(-1)).toMatchObject({
    route: `PUT ${PATH}`,
    body: {
      license_no: "001",
      other_workplace: null,
      hours: [1, 3, 5].map((weekday) => ({ ...monday, weekday })),
    },
  })
})

it("records that the newest version was completed", async () => {
  const api = stubApi({
    [`GET ${PATH}`]: { body: { practice_registrations: [registration] } },
    [`PUT ${PATH}/completion`]: { body: { practice_registrations: [] } },
  })
  renderWithClient(<PracticeSection userId={7} />)
  await userEvent.click(
    await screen.findByRole("button", { name: "Ghi hoàn tất" })
  )
  await waitFor(() => expect(api.count(`PUT ${PATH}/completion`)).toBe(1))
  expect(
    api.requests.find(({ route }) => route.startsWith("PUT"))?.body
  ).toMatchObject({ version_no: 2 })
})
