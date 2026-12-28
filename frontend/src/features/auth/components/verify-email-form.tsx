import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSlot,
} from "@/components/ui/input-otp"

import { authQueries, resendEmailOtp, verifyEmailOtp } from "../api/auth"
import { ApiError } from "../api/client"
import { nextPage } from "../next-page"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"

const verifySchema = z.object({
  email: z.email("Please enter a valid email address."),
  code: z.string().regex(/^\d{6}$/, "Enter the 6-digit verification code."),
})

export function VerifyEmailPage({
  initialEmail = "",
}: {
  initialEmail?: string
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const [statusMessage, setStatusMessage] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const verifyMutation = useMutation({
    mutationFn: verifyEmailOtp,
    onSuccess: async () => {
      // The code may be entered without a session, such as on another device...
      const user = await queryClient.fetchQuery({
        ...authQueries.me(),
        staleTime: 0,
      })
      await navigate(user ? nextPage(user) : { to: "/login" })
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
      setFormError("Unable to verify code right now. Please try again.")
    },
  })

  const resendMutation = useMutation({
    mutationFn: resendEmailOtp,
    onSuccess: () => {
      setStatusMessage(
        "If this address still needs verifying, a new code is on its way."
      )
      setFormError(null)
    },
    onError: (error) => {
      setStatusMessage(null)
      setFormError(
        error instanceof ApiError
          ? error.message
          : "Unable to resend verification code right now."
      )
    },
  })

  const form = useForm({
    defaultValues: {
      email: initialEmail,
      code: "",
    },
    validators: {
      onSubmit: verifySchema,
    },
    onSubmit: async ({ value }) => {
      setFormError(null)
      setStatusMessage(null)
      setFieldErrors({})
      await verifyMutation.mutateAsync({
        email: value.email.trim(),
        code: value.code.trim(),
      })
    },
  })

  return (
    <AuthShell
      title="Verify your email"
      description="Enter the 6-digit code sent to your email address."
      footer={
        <>
          Back to <Link to="/login">Sign in</Link>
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

          {statusMessage ? (
            <p
              role="status"
              className="rounded-lg bg-muted px-3 py-2 text-sm text-foreground"
            >
              {statusMessage}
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

          <form.Field name="code">
            {(field) => (
              <Field>
                <FieldLabel htmlFor="otp-code">Verification code</FieldLabel>
                <div className="flex justify-center pt-1">
                  <InputOTP
                    id="otp-code"
                    maxLength={6}
                    value={field.state.value}
                    onChange={(value) => field.handleChange(value)}
                    aria-invalid={
                      field.state.meta.errors.length > 0 ||
                      Boolean(fieldErrors.code)
                    }
                  >
                    <InputOTPGroup>
                      <InputOTPSlot index={0} className="size-11 text-base" />
                      <InputOTPSlot index={1} className="size-11 text-base" />
                      <InputOTPSlot index={2} className="size-11 text-base" />
                      <InputOTPSlot index={3} className="size-11 text-base" />
                      <InputOTPSlot index={4} className="size-11 text-base" />
                      <InputOTPSlot index={5} className="size-11 text-base" />
                    </InputOTPGroup>
                  </InputOTP>
                </div>
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.code}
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
                  disabled={isSubmitting || verifyMutation.isPending}
                >
                  {isSubmitting || verifyMutation.isPending
                    ? "Verifying..."
                    : "Verify email"}
                </Button>
              )}
            </form.Subscribe>
          </Field>

          <Field>
            <form.Subscribe selector={(state) => state.values.email}>
              {(email) => (
                <Button
                  type="button"
                  variant="outline"
                  className="w-full"
                  disabled={!email.trim() || resendMutation.isPending}
                  onClick={() => resendMutation.mutate(email.trim())}
                >
                  {resendMutation.isPending ? "Sending..." : "Resend code"}
                </Button>
              )}
            </form.Subscribe>
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
