import "@testing-library/jest-dom/vitest"
import { cleanup } from "@testing-library/react"
import { afterEach } from "vitest"

afterEach(cleanup)

// jsdom has no Web Locks, which the API client uses to renew the session...
Object.defineProperty(navigator, "locks", {
  value: {
    request: (_name: string, change: () => Promise<unknown>) => change(),
  },
})
