import { useQuery } from "@tanstack/react-query"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { toast } from "sonner"
import { beforeEach, expect, it, vi } from "vitest"

import { ApiError } from "@/features/auth"
import { renderWithClient } from "@/test/render"

import { managementKeys } from "../api/management"
import { useManagementMutation } from "./use-management-mutation"

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

beforeEach(() => vi.clearAllMocks())

function setup(mutationFn: () => Promise<unknown>) {
  const queryFn = vi.fn(async () => "roles")

  function Example() {
    useQuery({ queryKey: managementKeys.roles, queryFn })
    const save = useManagementMutation({ mutationFn, success: "Saved" })
    return <button onClick={() => save.mutate(undefined)}>Save</button>
  }

  renderWithClient(<Example />)
  return queryFn
}

it("refetches management data and says so after a change", async () => {
  const queryFn = setup(async () => undefined)
  await waitFor(() => expect(queryFn).toHaveBeenCalledTimes(1))

  await userEvent.click(screen.getByRole("button", { name: "Save" }))

  await waitFor(() => expect(queryFn).toHaveBeenCalledTimes(2))
  expect(toast.success).toHaveBeenCalledWith("Saved")
})

it("reports a failure without refetching", async () => {
  const queryFn = setup(() => Promise.reject(new ApiError(403, {})))

  await userEvent.click(screen.getByRole("button", { name: "Save" }))

  await waitFor(() => expect(toast.error).toHaveBeenCalledOnce())
  expect(toast.success).not.toHaveBeenCalled()
  expect(queryFn).toHaveBeenCalledTimes(1)
})

it("leaves validation errors to the form", async () => {
  const mutationFn = vi.fn(() => Promise.reject(new ApiError(422, {})))
  setup(mutationFn)

  await userEvent.click(screen.getByRole("button", { name: "Save" }))

  await waitFor(() => expect(mutationFn).toHaveBeenCalled())
  expect(toast.error).not.toHaveBeenCalled()
})
