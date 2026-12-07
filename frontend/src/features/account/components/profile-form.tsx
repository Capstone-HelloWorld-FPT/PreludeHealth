import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import { Field, FieldError, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { ApiError } from "@/features/auth"
import type { AuthUser, BiologicalSex } from "@/features/auth"

import { useUpdateProfile } from "../hooks/use-account"
import { SettingsRow } from "./settings-row"

const biologicalSexOptions: Array<{ value: BiologicalSex; label: string }> = [
  { value: "female", label: "Female" },
  { value: "male", label: "Male" },
  { value: "intersex", label: "Intersex" },
]

const profileSchema = z.object({
  first_name: z.string().trim().min(1, "First name is required.").max(100),
  middle_name: z.string().trim().max(100),
  last_name: z.string().trim().min(1, "Last name is required.").max(100),
  biological_sex: z.enum(["male", "female", "intersex"], {
    error: "Please select your biological sex.",
  }),
  date_of_birth: z
    .string()
    .min(1, "Date of birth is required.")
    .refine(
      (value) => value < today(),
      "The date of birth must be in the past."
    ),
})

type FieldName = keyof z.infer<typeof profileSchema>

export function ProfileForm({
  user,
  onCancel,
}: {
  user: AuthUser
  onCancel: () => void
}) {
  const [serverErrors, setServerErrors] = useState<
    Partial<Record<FieldName, string>>
  >({})
  const [formError, setFormError] = useState<string | null>(null)
  const mutation = useUpdateProfile()

  const form = useForm({
    defaultValues: {
      first_name: user.first_name,
      middle_name: user.middle_name ?? "",
      last_name: user.last_name,
      biological_sex: user.biological_sex ?? "",
      date_of_birth: user.date_of_birth ?? "",
    },
    validators: { onSubmit: profileSchema },
    onSubmit: async ({ value, formApi }) => {
      setServerErrors({})
      setFormError(null)
      try {
        const { account: saved } = await mutation.mutateAsync({
          first_name: value.first_name.trim(),
          middle_name: value.middle_name.trim() || null,
          last_name: value.last_name.trim(),
          biological_sex: value.biological_sex as BiologicalSex,
          date_of_birth: value.date_of_birth,
        })
        formApi.reset({
          first_name: saved.first_name,
          middle_name: saved.middle_name ?? "",
          last_name: saved.last_name,
          biological_sex: saved.biological_sex ?? "",
          date_of_birth: saved.date_of_birth ?? "",
        })
      } catch (error) {
        if (error instanceof ApiError && error.errors) {
          setServerErrors(
            Object.fromEntries(
              Object.entries(error.errors).map(([key, messages]) => [
                key,
                messages[0],
              ])
            )
          )
          return
        }
        setFormError(
          error instanceof ApiError
            ? error.message
            : "Unable to save your profile right now. Please try again."
        )
      }
    },
  })

  const errorsFor = (name: FieldName, clientErrors: Array<unknown>) => {
    const server = serverErrors[name]
    return [
      ...(clientErrors as Array<{ message?: string } | undefined>),
      ...(server ? [{ message: server }] : []),
    ]
  }

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        void form.handleSubmit()
      }}
    >
      {formError ? (
        <p
          role="alert"
          className="mb-2 rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive"
        >
          {formError}
        </p>
      ) : null}

      <SettingsRow label="Name">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          {(
            [
              ["first_name", "First", "given-name"],
              ["middle_name", "Middle (optional)", "additional-name"],
              ["last_name", "Last", "family-name"],
            ] as const
          ).map(([name, label, autoComplete]) => (
            <form.Field key={name} name={name}>
              {(field) => {
                const errors = errorsFor(name, field.state.meta.errors)
                return (
                  <Field data-invalid={errors.length > 0 || undefined}>
                    <FieldLabel
                      htmlFor={`settings-${name}`}
                      className="text-xs font-normal text-muted-foreground"
                    >
                      {label}
                    </FieldLabel>
                    <Input
                      className="h-10"
                      id={`settings-${name}`}
                      name={name}
                      autoComplete={autoComplete}
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(event) =>
                        field.handleChange(event.target.value)
                      }
                      aria-invalid={errors.length > 0}
                    />
                    <FieldError errors={errors} />
                  </Field>
                )
              }}
            </form.Field>
          ))}
        </div>
      </SettingsRow>

      <form.Field name="biological_sex">
        {(field) => {
          const errors = errorsFor("biological_sex", field.state.meta.errors)
          return (
            <SettingsRow
              label="Biological sex"
              htmlFor="settings-biological_sex"
            >
              <Field
                data-invalid={errors.length > 0 || undefined}
                className="sm:max-w-xs"
              >
                <Select
                  items={biologicalSexOptions}
                  value={field.state.value || null}
                  onValueChange={(value) => field.handleChange(value ?? "")}
                >
                  <SelectTrigger
                    id="settings-biological_sex"
                    className="w-full data-[size=default]:h-10"
                    aria-invalid={errors.length > 0}
                  >
                    <SelectValue placeholder="Select..." />
                  </SelectTrigger>
                  <SelectContent>
                    {biologicalSexOptions.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {option.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <FieldError errors={errors} />
              </Field>
            </SettingsRow>
          )
        }}
      </form.Field>

      <form.Field name="date_of_birth">
        {(field) => {
          const errors = errorsFor("date_of_birth", field.state.meta.errors)
          return (
            <SettingsRow label="Date of birth" htmlFor="settings-date_of_birth">
              <Field
                data-invalid={errors.length > 0 || undefined}
                className="sm:max-w-xs"
              >
                <Input
                  className="h-10"
                  id="settings-date_of_birth"
                  name="date_of_birth"
                  type="date"
                  autoComplete="bday"
                  max={today()}
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)}
                  aria-invalid={errors.length > 0}
                />
                <FieldError errors={errors} />
              </Field>
            </SettingsRow>
          )
        }}
      </form.Field>

      <form.Subscribe
        selector={(state) => [state.isDirty, state.isSubmitting] as const}
      >
        {([isDirty, isSubmitting]) => (
          <div className="flex flex-col-reverse items-stretch gap-2 pt-6 sm:flex-row sm:items-center sm:justify-end">
            {mutation.isSuccess && !isDirty ? (
              <p
                role="status"
                className="text-sm text-muted-foreground sm:mr-auto"
              >
                Changes saved.
              </p>
            ) : null}
            <Button type="button" variant="ghost" onClick={onCancel}>
              Close
            </Button>
            <Button type="submit" disabled={!isDirty || isSubmitting}>
              {isSubmitting ? "Saving..." : "Save changes"}
            </Button>
          </div>
        )}
      </form.Subscribe>
    </form>
  )
}

/** Today as YYYY-MM-DD in the user's own timezone, as a date input reads it. */
function today() {
  const now = new Date()
  const offset = now.getTimezoneOffset() * 60_000
  return new Date(now.getTime() - offset).toISOString().slice(0, 10)
}
