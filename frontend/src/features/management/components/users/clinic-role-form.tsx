import { useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { FormError, homeKeys, skillLabels } from "@/features/home"

import { managementQueries, setClinicRole } from "../../api/management"
import type { ClinicRole } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { SheetSection } from "../shared/section"

type Skill = keyof typeof skillLabels

/** Makes somebody a doctor or a therapist. Nobody who may not manage roles sees it. */
export function ClinicRoleSection({ userId }: { userId: number }) {
  const { data } = useQuery(managementQueries.clinicRole(userId))
  if (!data) return null
  return (
    <SheetSection
      title="Work in the clinic"
      description="Who can be chosen as a patient's doctor or therapist. What they may do still comes from their roles."
    >
      <ClinicRoleForm key={JSON.stringify(data)} userId={userId} role={data} />
    </SheetSection>
  )
}

function ClinicRoleForm({
  userId,
  role,
}: {
  userId: number
  role: ClinicRole
}) {
  const [isDoctor, setIsDoctor] = useState(role.max_patients !== null)
  const [max, setMax] = useState(String(role.max_patients ?? 20))
  const [chosen, setChosen] = useState<Array<Skill>>(role.skills)
  const queryClient = useQueryClient()
  const save = useManagementMutation({
    mutationFn: async (payload: ClinicRole) => {
      await setClinicRole(userId, payload)
      // Who can be chosen as a doctor or therapist, and who gets shifts.
      void queryClient.invalidateQueries({ queryKey: homeKeys.all })
    },
    success: "Saved",
  })

  return (
    <form
      className="space-y-3 rounded-xl border bg-muted/30 p-3"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate({
          max_patients: isDoctor ? Number(max) : null,
          skills: chosen,
        })
      }}
    >
      <div className="flex min-h-9 flex-wrap items-center gap-x-4 gap-y-2">
        <label className="flex cursor-pointer items-center gap-3">
          <Checkbox checked={isDoctor} onCheckedChange={setIsDoctor} />
          Doctor
        </label>
        {isDoctor && (
          <label className="flex items-center gap-2 text-muted-foreground">
            Up to
            <Input
              type="number"
              required
              min={0}
              max={1000}
              className="w-20"
              value={max}
              onChange={(event) => setMax(event.target.value)}
            />
            patients
          </label>
        )}
      </div>
      {(Object.entries(skillLabels) as Array<[Skill, string]>).map(
        ([skill, label]) => (
          <label key={skill} className="flex cursor-pointer items-center gap-3">
            <Checkbox
              checked={chosen.includes(skill)}
              onCheckedChange={(isChecked) =>
                setChosen(
                  isChecked
                    ? [...chosen, skill]
                    : chosen.filter((it) => it !== skill)
                )
              }
            />
            {label}
          </label>
        )
      )}
      <FormError error={save.error} />
      <Button type="submit" size="sm" disabled={save.isPending}>
        Save
      </Button>
    </form>
  )
}
