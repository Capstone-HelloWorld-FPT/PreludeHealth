import { useEffect, useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Navigate, useNavigate } from "@tanstack/react-router"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSlot,
} from "@/components/ui/input-otp"

import { authQueries, resendEmailOtp, verifyEmailOtp } from "../api/auth"
import { ApiError } from "../api/client"
import { useCurrentUser, useLogout } from "../hooks/use-auth"
import { nextPage } from "../next-page"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"

const RESEND_COOLDOWN_SECONDS = 60

const verifySchema = z.object({
  code: z.string().regex(/^\d{6}$/, "Enter the 6-digit verification code."),
})

export function VerifyEmailPage() {
  const { data: user, isPending } = useCurrentUser()

  if (isPending) {
    return (
      <AuthShell
        title="Verify your email"
        description="Loading your account details..."
      >
        <div className="py-6 text-center text-sm text-muted-foreground">
          Loading...
        </div>
      </AuthShell>
    )
  }

  if (!user) return <Navigate to="/login" />
  if (user.email_verified_at) return <Navigate {...nextPage(user)} />

  return <VerifyEmailForm email={user.email} />
}

function VerifyEmailForm({ email }: { email: string }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const logoutMutation = useLogout()
  const [formError, setFormError] = useState<string | null>(null)
  const [statusMessage, setStatusMessage] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [cooldown, setCooldown] = useState(0)

  useEffect(() => {
    if (cooldown <= 0) return
    const timer = window.setTimeout(() => setCooldown((c) => c - 1), 1000)
    return () => window.clearTimeout(timer)
  }, [cooldown])

  const verifyMutation = useMutation({
    mutationFn: verifyEmailOtp,
    onSuccess: async () => {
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
      setStatusMessage("A new verification code has been sent to your email.")
      setFormError(null)
      setCooldown(RESEND_COOLDOWN_SECONDS)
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
        email,
        code: value.code.trim(),
      })
    },
  })

  return (
    <AuthShell
      title="Verify your email"
      description={
        <>
          Enter the 6-digit code sent to{" "}
          <span className="font-medium text-foreground">{email}</span>.
        </>
      }
      footer={
        <>
          Wrong email?{" "}
          <button
            type="button"
            className="cursor-pointer underline underline-offset-4 hover:text-primary disabled:opacity-50"
            disabled={logoutMutation.isPending}
            onClick={() => {
              logoutMutation.mutate(undefined, {
                onSuccess: () => void navigate({ to: "/login" }),
              })
            }}
          >
            Sign out
          </button>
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

          <form.Field name="code">
            {(field) => (
              <Field>
                <FieldLabel htmlFor="otp-code" className="sr-only">
                  Verification code
                </FieldLabel>
                <div className="flex justify-center pt-1">
                  <InputOTP
                    id="otp-code"
                    maxLength={6}
                    autoFocus
                    autoComplete="one-time-code"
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
            <Button
              type="button"
              variant="outline"
              className="w-full"
              disabled={resendMutation.isPending || cooldown > 0}
              onClick={() => resendMutation.mutate(email)}
            >
              {resendMutation.isPending
                ? "Sending..."
                : cooldown > 0
                  ? `Resend code (${cooldown}s)`
                  : "Resend code"}
            </Button>
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
