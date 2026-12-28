import { describe, expect, it } from "vitest"

import { ApiError } from "@/features/auth"

import { describeNode, errorMessage, toInstant } from "./format"
import type { PermissionCatalog } from "../../types"

const catalog: PermissionCatalog = {
  super_wildcard: "*",
  modules: [
    {
      key: "roles",
      label: "Roles",
      wildcard: "roles.*",
      permissions: [
        {
          node: "roles.view",
          module: "roles",
          label: "View roles",
          description: "",
          sensitive: false,
        },
      ],
    },
  ],
}

describe("describeNode", () => {
  it.each([
    ["*", "Mọi quyền"],
    ["roles.*", "Mọi quyền · Roles"],
    ["roles.view", "View roles"],
    ["retired.node", "retired.node"],
  ])("describes %s as %s", (node, label) => {
    expect(describeNode(node, catalog)).toBe(label)
  })

  it("shows the node itself until the catalog loads", () => {
    expect(describeNode("roles.view", undefined)).toBe("roles.view")
  })
})

describe("errorMessage", () => {
  it("doesn't blame the account when the server can't be reached", () => {
    expect(errorMessage(new TypeError("Failed to fetch"))).toMatch(
      /không thể kết nối máy chủ/i
    )
  })

  it("explains a missing permission", () => {
    expect(errorMessage(new ApiError(403, {}))).toMatch(/không có quyền/)
  })

  it("prefers a field's message over the general one", () => {
    const error = new ApiError(422, {
      detail: "validation failed",
      errors: [{ location: "body.name", message: "Already taken." }],
    })
    expect(errorMessage(error)).toBe("Already taken.")
  })
})

describe("toInstant", () => {
  it("leaves out an empty expiry", () => {
    expect(toInstant("")).toBeUndefined()
  })

  it("keeps the same moment, in UTC", () => {
    const local = "2030-05-01T09:30"
    expect(toInstant(local)).toMatch(/Z$/)
    expect(new Date(toInstant(local)!)).toEqual(new Date(local))
  })
})
