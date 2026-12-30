import { queryOptions } from "@tanstack/react-query"

import { apiFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { Limb, Person, Title } from "@/features/home"

export type SettingValue = number | boolean | string

export type Setting = {
  key: string
  label: string
  kind: "clinical" | "technical"
  /** Null while nobody saved one. */
  value: SettingValue | null
  suggested: SettingValue | null
  /** What applies while nobody saved a value: only `default` does. */
  effect: "must_set" | "suggested" | "default"
  choices: Array<string>
  is_switch: boolean
}

export type Exercise = {
  id: string
  code: string
  name: string
  reference: string
  usual_time: string
  procedure_number: string
  body_regions: Array<Limb>
  is_active: boolean
  locks: Array<string>
  too_early: Array<string>
  cautions: Array<string>
  not_stated: Array<"locks" | "cautions">
  prerequisites: Array<{ code: string; name: string }>
  rules_version: number
  needs_new_review: boolean
  reviewed_by: Person | null
  reviewed_by_title?: Title | null
  reviewed_at: string | null
}

export const clinicQueries = {
  settings: () =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "settings"],
      queryFn: async () =>
        (await apiFetch<{ settings: Array<Setting> }>("/api/settings"))
          .settings,
    }),
  exercises: () =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "exercises", "rules"],
      queryFn: async () =>
        (await apiFetch<{ exercises: Array<Exercise> }>("/api/exercises"))
          .exercises,
    }),
}
