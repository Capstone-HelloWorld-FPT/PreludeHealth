import { queryOptions, useMutation } from "@tanstack/react-query"

import { apiError, apiFetch, authFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { Person } from "@/features/home"

export type Delegation = {
  id: string
  from: Person
  to: Person
  role: { id: number; label: string }
  starts_on: string
  /** The last day, included. */
  ends_on: string
  has_approval: boolean
  revoked_at: string | null
  created_at: string
}

export type DelegationOptions = {
  /** Empty for an account that may only look, such as a stand-in. */
  roles: Array<{ account: Person; role: Delegation["role"] }>
  doctors: Array<Person & { from: string; until: string | null }>
}

const key = [...homeKeys.all, "head-delegations"] as const

export const delegationQueries = {
  list: () =>
    queryOptions({
      retry,
      queryKey: key,
      queryFn: async () =>
        (
          await apiFetch<{ delegations: Array<Delegation> }>(
            "/api/head-delegations"
          )
        ).delegations,
    }),
  options: () =>
    queryOptions({
      retry,
      queryKey: [...key, "options"],
      queryFn: () =>
        apiFetch<DelegationOptions>("/api/head-delegations/options"),
    }),
}

/** Stores a signed document, and answers the ID that the delegation names. */
export async function uploadDelegationFile(file: File) {
  const response = await authFetch("/api/head-delegation-files", {
    method: "POST",
    body: file,
  })
  if (!response.ok) throw await apiError(response)
  return ((await response.json()) as { file_id: string }).file_id
}

/** Opens a delegation's file in a new tab. A plain link can't carry the access token. */
export const useOpenFile = () =>
  useMutation({
    mutationFn: async (path: string) => {
      // Before anything is awaited, or the browser blocks it as a pop-up.
      const tab = window.open("", "_blank")
      try {
        const response = await authFetch(path)
        if (!response.ok) throw await apiError(response)
        const url = URL.createObjectURL(await response.blob())
        if (tab) tab.location.href = url
        // Long enough for the tab to read it.
        setTimeout(() => URL.revokeObjectURL(url), 60_000)
      } catch (error) {
        tab?.close()
        throw error
      }
    },
  })
