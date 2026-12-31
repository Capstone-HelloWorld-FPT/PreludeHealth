import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { loginUser, signedIn } from "../api/auth"
import { ApiError } from "../api/client"
import { nextPage } from "../next-page"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"

const loginSchema = z.object({
  email: z.email("Hãy nhập địa chỉ email hợp lệ."),
  password: z.string().min(1, "Bạn chưa nhập mật khẩu."),
})

export function LoginPage({ redirectTo }: { redirectTo?: string }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const loginMutation = useMutation({
    mutationFn: loginUser,
    onSuccess: async ({ account: user }) => {
      await signedIn(queryClient, user)
      if (user.email_verified_at && redirectTo) {
        await navigate({ href: redirectTo })
        return
      }
      await navigate(nextPage(user))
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
      setFormError("Hiện chưa đăng nhập được. Bạn thử lại sau.")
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
      title="Chào mừng đến với Prelude Health"
      description={
        <>
          Người nhà có mã mời? <Link to="/register">Đăng ký</Link>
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
                  placeholder="ten@example.com"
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
                <FieldLabel htmlFor={field.name}>Mật khẩu</FieldLabel>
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

          <Link
            to="/forgot-password"
            className="self-end text-sm underline underline-offset-4"
          >
            Quên mật khẩu?
          </Link>

          <Field>
            <form.Subscribe selector={(state) => state.isSubmitting}>
              {(isSubmitting) => (
                <Button
                  type="submit"
                  className="w-full"
                  disabled={isSubmitting || loginMutation.isPending}
                >
                  {isSubmitting || loginMutation.isPending
                    ? "Đang đăng nhập..."
                    : "Đăng nhập"}
                </Button>
              )}
            </form.Subscribe>
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
