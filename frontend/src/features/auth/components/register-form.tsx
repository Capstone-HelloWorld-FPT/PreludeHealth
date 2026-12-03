import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldSeparator,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

import { registerUser } from "../api/auth"
import { ApiError } from "../api/client"
import type { BiologicalSex } from "../types"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"
import { GoogleAuthButton } from "./google-auth-button"

const biologicalSexOptions: Array<{ value: BiologicalSex; label: string }> = [
  { value: "female", label: "Female" },
  { value: "male", label: "Male" },
  { value: "intersex", label: "Intersex" },
]

const registerSchema = z
  .object({
    first_name: z.string().trim().min(1, "First name is required.").max(100),
    middle_name: z.string().trim().max(100),
    last_name: z.string().trim().min(1, "Last name is required.").max(100),
    biological_sex: z.enum(["male", "female", "intersex"], {
      error: "Please select your biological sex.",
    }),
    date_of_birth: z.string().min(1, "Date of birth is required."),
    email: z.email("Please enter a valid email address."),
    password: z.string().min(8, "Password must be at least 8 characters."),
    password_confirmation: z.string().min(1, "Please confirm your password."),
  })
  .refine((data) => data.password === data.password_confirmation, {
    message: "Passwords do not match.",
    path: ["password_confirmation"],
  })

export function RegisterPage() {
  const navigate = useNavigate()
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const registerMutation = useMutation({
    mutationFn: registerUser,
    onSuccess: async ({ email }) => {
      await navigate({
        to: "/verify-email",
        search: { email },
      })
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
      setFormError("Unable to create account right now. Please try again.")
    },
  })

  const form = useForm({
    defaultValues: {
      first_name: "",
      middle_name: "",
      last_name: "",
      biological_sex: "" as BiologicalSex | "",
      date_of_birth: "",
      email: "",
      password: "",
      password_confirmation: "",
    },
    validators: {
      onSubmit: registerSchema,
    },
    onSubmit: async ({ value }) => {
      setFormError(null)
      setFieldErrors({})
      await registerMutation.mutateAsync({
        first_name: value.first_name.trim(),
        middle_name: value.middle_name.trim() || null,
        last_name: value.last_name.trim(),
        biological_sex: value.biological_sex as BiologicalSex,
        date_of_birth: value.date_of_birth,
        email: value.email.trim(),
        password: value.password,
        password_confirmation: value.password_confirmation,
      })
    },
  })

  return (
    <AuthShell
      title="Create your account"
      description={
        <>
          Already have an account? <Link to="/login">Sign in</Link>
        </>
      }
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

          <form.Field name="email">
            {(field) => (
              <Field>
                <FieldLabel htmlFor={field.name}>Email</FieldLabel>
                <Input
                  id={field.name}
                  name={field.name}
                  type="email"
                  autoComplete="email"
                  placeholder="m@example.com"
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)}
                  aria-invalid={
                    field.state.meta.errors.length > 0 ||
                    Boolean(fieldErrors.email)
                  }
                />
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.email}
                />
              </Field>
            )}
          </form.Field>

          <form.Field name="password">
            {(field) => (
              <Field>
                <FieldLabel htmlFor={field.name}>Password</FieldLabel>
                <Input
                  id={field.name}
                  name={field.name}
                  type="password"
                  autoComplete="new-password"
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)}
                  aria-invalid={
                    field.state.meta.errors.length > 0 ||
                    Boolean(fieldErrors.password)
                  }
                />
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.password}
                />
              </Field>
            )}
          </form.Field>

          <form.Field name="password_confirmation">
            {(field) => (
              <Field>
                <FieldLabel htmlFor={field.name}>Confirm password</FieldLabel>
                <Input
                  id={field.name}
                  name={field.name}
                  type="password"
                  autoComplete="new-password"
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)}
                  aria-invalid={
                    field.state.meta.errors.length > 0 ||
                    Boolean(fieldErrors.password_confirmation)
                  }
                />
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.password_confirmation}
                />
              </Field>
            )}
          </form.Field>

          <Field>
            <form.Subscribe selector={(state) => state.isSubmitting}>
              {(isSubmitting) => (
                <Button
                  type="submit"
                  className="w-full"
                  disabled={isSubmitting || registerMutation.isPending}
                >
                  {isSubmitting || registerMutation.isPending
                    ? "Creating account..."
                    : "Create account"}
                </Button>
              )}
            </form.Subscribe>
          </Field>

          <FieldSeparator>Or</FieldSeparator>

          <Field>
            <GoogleAuthButton label="Continue with Google" />
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
