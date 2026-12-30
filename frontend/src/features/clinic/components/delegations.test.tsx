import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { addDays, clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { Delegations } from "./delegations"

const today = clinicToday()
const head = { id: 7, full_name: "Test Head" }
const role = { id: 3, label: "Head role" }
const doctor = (id: number, change: object = {}) => ({
  id,
  full_name: `Doctor ${id}`,
  from: "2020-01-01",
  until: null,
  ...change,
})
const delegation = (id: string, change: object = {}) => ({
  id,
  from: head,
  to: { id: 8, full_name: `Stand-in ${id}` },
  role,
  starts_on: today,
  ends_on: today,
  has_approval: false,
  revoked_at: null,
  created_at: `${today}T00:00:00Z`,
  ...change,
})

function open(list: Array<object>, mayLend = true) {
  const api = stubApi({
    "GET /api/head-delegations": { body: { delegations: list } },
    "GET /api/head-delegations/options": {
      body: {
        roles: mayLend
          ? [
              { account: { id: 1, full_name: "Someone Else" }, role },
              { account: head, role },
            ]
          : [],
        doctors: [
          doctor(7),
          doctor(8),
          doctor(9, { from: addDays(today, 1) }),
          doctor(10, { until: addDays(today, 5) }),
        ],
      },
    },
    "POST /api/head-delegation-files": { body: { file_id: "file" } },
    "POST /api/head-delegations": { status: 201 },
    "DELETE /api/head-delegations/a": { status: 204 },
  })
  renderWithClient(<Delegations accountId={7} />)
  return api
}

it("lends the head's own role to a doctor who qualifies for those days", async () => {
  const api = open([])
  await userEvent.click(
    await screen.findByRole("button", { name: "Tạo ủy quyền" })
  )
  const dialog = within(screen.getByRole("dialog"))
  const until = addDays(today, 10)
  await userEvent.type(dialog.getByLabelText("Đến hết ngày"), until)

  // Not the head, nor who starts too late or whose licence ends too early.
  const choice = dialog.getByLabelText("Người thay")
  expect(
    within(choice)
      .getAllByRole("option")
      .map((option) => option.textContent)
  ).toEqual(["Chọn…", "Doctor 8"])
  await userEvent.selectOptions(choice, "Doctor 8")

  const submit = dialog.getByRole("button", { name: "Tạo ủy quyền" })
  expect(submit).toBeDisabled()
  await userEvent.upload(
    dialog.getByLabelText("Văn bản ủy quyền đã ký"),
    new File(["%PDF"], "signed.pdf", { type: "application/pdf" })
  )
  await userEvent.click(submit)

  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "POST /api/head-delegations",
      body: {
        from_account_id: 7,
        to_account_id: 8,
        role_id: 3,
        starts_on: today,
        ends_on: until,
        document_file_id: "file",
      },
    })
  )
  expect(api.count("POST /api/head-delegation-files")).toBe(1)
  await waitFor(() =>
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
  )
})

it("revokes only after a confirmation, and only what still runs", async () => {
  const api = open([
    delegation("a"),
    delegation("b", { ends_on: addDays(today, -1) }),
    delegation("c", { revoked_at: `${today}T00:00:00Z` }),
  ])
  await userEvent.click(await screen.findByRole("button", { name: "Thu hồi" }))
  expect(api.count("DELETE /api/head-delegations/a")).toBe(0)
  await userEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Thu hồi",
    })
  )
  await waitFor(() =>
    expect(api.count("DELETE /api/head-delegations/a")).toBe(1)
  )
  expect(screen.getByText("Đã hết hạn")).toBeInTheDocument()
  expect(screen.getByText("Đã thu hồi")).toBeInTheDocument()
})

it("only shows the list to a stand-in", async () => {
  open([delegation("a")], false)
  expect(await screen.findByText("Đang hiệu lực")).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Thu hồi" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Tạo ủy quyền" })).toBeNull()
})
