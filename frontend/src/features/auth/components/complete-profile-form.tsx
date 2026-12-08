import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

import { authKeys, completeProfile } from "../api/auth"
import { ApiError } from "../api/client"
import { useCurrentUser } from "../hooks/use-auth"
import type { BiologicalSex } from "../types"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"

const biologicalSexOptions: Array<{ value: BiologicalSex; label: string }> = [
  { value: "female", label: "Female" },
  { value: "male", label: "Male" },
  { value: "intersex", label: "Intersex" },
]

const completeProfileSchema = z.object({
  first_name: z.string().trim().min(1, "First name is required.").max(100),
  middle_name: z.string().trim().max(100),
  last_name: z.string().trim().min(1, "Last name is required.").max(100),
  biological_sex: z.enum(["male", "female", "intersex"], {
    error: "Please select your biological sex.",
  }),
  date_of_birth: z.string().min(1, "Date of birth is required."),
})

export function CompleteProfilePage() {
  const navigate = useNavigate()
  const { data: user, isPending } = useCurrentUser()

  if (isPending) {
    return (
      <AuthShell
        title="Complete your profile"
        description="Loading your account details..."
      >
        <div className="py-6 text-center text-sm text-muted-foreground">
          Loading...
        </div>
      </AuthShell>
    )
  }

  if (!user) {
    void navigate({ to: "/login" })
    return null
  }

  return (
    <CompleteProfileForm
      initialFirstName={user.first_name}
      initialMiddleName={user.middle_name ?? ""}
      initialLastName={user.last_name}
      initialBiologicalSex={user.biological_sex ?? ""}
      initialDateOfBirth={user.date_of_birth ?? ""}
    />
  )
}

function CompleteProfileForm({
  initialFirstName,
  initialMiddleName,
  initialLastName,
  initialBiologicalSex,
  initialDateOfBirth,
}: {
  initialFirstName: string
  initialMiddleName: string
  initialLastName: string
  initialBiologicalSex: BiologicalSex | ""
  initialDateOfBirth: string
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const mutation = useMutation({
    mutationFn: completeProfile,
    onSuccess: async ({ account: user }) => {
      queryClient.setQueryData(authKeys.me, user)
      await navigate({ to: "/home" })
    },
    onError: (error) => {
      if (error instanceof ApiError) {
        if (error.errors) {
          const next: Record<string, string> = {}
          for (const [key, messages] of Object.entries(error.errors)) {
            if (messages[0]) next[key] = messages[0]
          }
          setFieldErrors(next)
          setFormError(null)
          return
        }
        setFormError(error.message)
        return
      }
      setFormError("Unable to save profile right now. Please try again.")
    },
  })

  const form = useForm({
    defaultValues: {
      first_name: initialFirstName,
      middle_name: initialMiddleName,
      last_name: initialLastName,
      biological_sex: initialBiologicalSex,
      date_of_birth: initialDateOfBirth,
    },
    validators: {
      onSubmit: completeProfileSchema,
    },
    onSubmit: async ({ value }) => {
      setFormError(null)
      setFieldErrors({})
      await mutation.mutateAsync({
        first_name: value.first_name.trim(),
        middle_name: value.middle_name.trim() || null,
        last_name: value.last_name.trim(),
        biological_sex: value.biological_sex as BiologicalSex,
        date_of_birth: value.date_of_birth,
      })
    },
  })

  return (
    <AuthShell
      title="Complete your profile"
      description="Add your health profile details to finish setting up your account."
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          event.stopPropagation()
          void form.handleSubmit()
        }}
        noValidate
      >
        <FieldGroup>
          {formError ? (
            <p
              role="alert"
              className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive"
            >
              {formError}
            </p>
          ) : null}

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <form.Field name="first_name">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>First name</FieldLabel>
                  <Input
                    id={field.name}
                    name={field.name}
                    autoComplete="given-name"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(event) => field.handleChange(event.target.value)}
                    aria-invalid={
                      field.state.meta.errors.length > 0 ||
                      Boolean(fieldErrors.first_name)
                    }
                  />
                  <FieldError
                    errors={field.state.meta.errors}
                    serverError={fieldErrors.first_name}
                  />
                </Field>
              )}
            </form.Field>

            <form.Field name="last_name">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Last name</FieldLabel>
                  <Input
                    id={field.name}
                    name={field.name}
                    autoComplete="family-name"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(event) => field.handleChange(event.target.value)}
                    aria-invalid={
                      field.state.meta.errors.length > 0 ||
                      Boolean(fieldErrors.last_name)
                    }
                  />
                  <FieldError
                    errors={field.state.meta.errors}
                    serverError={fieldErrors.last_name}
                  />
                </Field>
              )}
            </form.Field>
          </div>

          <form.Field name="middle_name">
            {(field) => (
              <Field>
                <FieldLabel htmlFor={field.name}>
                  Middle name{" "}
                  <span className="font-normal text-muted-foreground">
                    (optional)
                  </span>
                </FieldLabel>
                <Input
                  id={field.name}
                  name={field.name}
                  autoComplete="additional-name"
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)}
                  aria-invalid={
                    field.state.meta.errors.length > 0 ||
                    Boolean(fieldErrors.middle_name)
                  }
                />
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.middle_name}
                />
              </Field>
            )}
          </form.Field>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <form.Field name="biological_sex">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Biological sex</FieldLabel>
                  <Select
                    items={biologicalSexOptions}
                    value={field.state.value || null}
                    onValueChange={(value) => field.handleChange(value ?? "")}
                  >
                    <SelectTrigger
                      id={field.name}
                      className="w-full"
                      aria-invalid={
                        field.state.meta.errors.length > 0 ||
                        Boolean(fieldErrors.biological_sex)
                      }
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
                  <FieldError
                    errors={field.state.meta.errors}
                    serverError={fieldErrors.biological_sex}
                  />
                </Field>
              )}
            </form.Field>

            <form.Field name="date_of_birth">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Date of birth</FieldLabel>
                  <Input
                    id={field.name}
                    name={field.name}
                    type="date"
                    autoComplete="bday"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(event) => field.handleChange(event.target.value)}
                    aria-invalid={
                      field.state.meta.errors.length > 0 ||
                      Boolean(fieldErrors.date_of_birth)
                    }
                  />
                  <FieldError
                    errors={field.state.meta.errors}
                    serverError={fieldErrors.date_of_birth}
                  />
                </Field>
              )}
            </form.Field>
          </div>

          <Field>
            <form.Subscribe selector={(state) => state.isSubmitting}>
              {(isSubmitting) => (
                <Button
                  type="submit"
                  className="w-full"
                  disabled={isSubmitting || mutation.isPending}
                >
                  {isSubmitting || mutation.isPending
                    ? "Saving..."
                    : "Save and continue"}
                </Button>
              )}
            </form.Subscribe>
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
