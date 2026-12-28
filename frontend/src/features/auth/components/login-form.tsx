import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation, useQueryClient } from "@tanstack/react-query"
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

import { authKeys, loginUser } from "../api/auth"
import { ApiError } from "../api/client"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"
import { GoogleAuthButton } from "./google-auth-button"

const loginSchema = z.object({
  email: z.email("Please enter a valid email address."),
  password: z.string().min(1, "Password is required."),
})

const oauthErrorMessages: Record<string, string> = {
  oauth_denied: "Google sign-in was cancelled.",
  account_suspended: "This account has been suspended.",
  oauth_unverified_email: "We couldn't confirm your Google email address.",
}

export function LoginPage({
  oauthError,
  redirectTo,
}: {
  oauthError?: string
  redirectTo?: string
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(
    oauthError ? (oauthErrorMessages[oauthError] ?? "Sign-in failed.") : null
  )
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const loginMutation = useMutation({
    mutationFn: loginUser,
    onSuccess: async ({ account: user }) => {
      queryClient.setQueryData(authKeys.me, user)
      if (user.profile_completed && redirectTo) {
        await navigate({ href: redirectTo })
        return
      }
      await navigate({
        to: user.profile_completed ? "/home" : "/complete-profile",
      })
    },
    onError: async (error) => {
      if (error instanceof ApiError) {
        if (
          error.status === 403 &&
          error.code === "email_unverified" &&
          error.email
        ) {
          await navigate({
            to: "/verify-email",
            search: { email: error.email },
          })
          return
        }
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
      setFormError("Unable to sign in right now. Please try again.")
    },
  })

  const form = useForm({
    defaultValues: {
      email: "",
      password: "",
    },
    validators: {
      onSubmit: loginSchema,
    },
    onSubmit: async ({ value }) => {
      setFormError(null)
      setFieldErrors({})
      await loginMutation.mutateAsync(value)
    },
  })

  return (
    <AuthShell
      title="Welcome to Prelude Health"
      description={
        <>
          Don&apos;t have an account? <Link to="/register">Sign up</Link>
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
                  autoComplete="current-password"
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

          <Field>
            <form.Subscribe selector={(state) => state.isSubmitting}>
              {(isSubmitting) => (
                <Button
                  type="submit"
                  className="w-full"
                  disabled={isSubmitting || loginMutation.isPending}
                >
                  {isSubmitting || loginMutation.isPending
                    ? "Signing in..."
                    : "Login"}
                </Button>
              )}
            </form.Subscribe>
          </Field>

          <FieldSeparator>Or</FieldSeparator>

          <Field>
            <GoogleAuthButton returnTo={redirectTo} />
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
