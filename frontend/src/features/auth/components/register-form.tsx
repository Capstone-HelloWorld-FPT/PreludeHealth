import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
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

import { registerUser, signedIn } from "../api/auth"
import { ApiError } from "../api/client"
import { nextPage } from "../next-page"
import { biologicalSexOptions, today } from "../profile-fields"
import type { BiologicalSex } from "../types"
import { AcceptTerms } from "./accept-terms"
import { AuthShell } from "./auth-shell"
import { FieldError } from "./field-error"

const registerSchema = z
  .object({
    first_name: z.string().trim().min(1, "Bạn chưa nhập tên.").max(100),
    middle_name: z.string().trim().max(100),
    last_name: z.string().trim().min(1, "Bạn chưa nhập họ.").max(100),
    biological_sex: z.enum(["male", "female", "intersex"], {
      error: "Hãy chọn giới tính sinh học.",
    }),
    date_of_birth: z
      .string()
      .min(1, "Bạn chưa chọn ngày sinh.")
      .refine((value) => value < today(), "Ngày sinh phải trước ngày hôm nay."),
    email: z.email("Hãy nhập địa chỉ email hợp lệ."),
    password: z
      .string()
      .min(8, "Mật khẩu phải có ít nhất 8 ký tự.")
      .max(128, "Mật khẩu tối đa 128 ký tự."),
    password_confirmation: z.string().min(1, "Bạn chưa xác nhận mật khẩu."),
    // The API says whether a code is needed and right.
    invitation_code: z.string(),
    accepts_terms: z
      .boolean()
      .refine(Boolean, "Hãy đọc và đồng ý điều khoản sử dụng."),
  })
  .refine((data) => data.password === data.password_confirmation, {
    message: "Mật khẩu xác nhận không khớp.",
    path: ["password_confirmation"],
  })

export function RegisterPage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})

  const registerMutation = useMutation({
    mutationFn: registerUser,
    onSuccess: async ({ account: user }) => {
      await signedIn(queryClient, user)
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
      setFormError("Hiện chưa tạo được tài khoản. Bạn thử lại sau.")
    },
  })

  const form = useForm({
    defaultValues: {
      first_name: "",
      middle_name: "",
      last_name: "",
      biological_sex: "",
      date_of_birth: "",
      email: "",
      password: "",
      password_confirmation: "",
      invitation_code: "",
      accepts_terms: false,
    },
    validators: {
      onSubmit: registerSchema,
    },
    onSubmit: async ({ value }) => {
      setFormError(null)
      setFieldErrors({})
      await registerMutation.mutateAsync({
        first_name: value.first_name.trim(),
        middle_name: value.middle_name.trim() || undefined,
        last_name: value.last_name.trim(),
        biological_sex: value.biological_sex as BiologicalSex,
        date_of_birth: value.date_of_birth,
        email: value.email.trim(),
        password: value.password,
        invitation_code: value.invitation_code.trim(),
        accepts_terms: value.accepts_terms,
      })
    },
  })

  return (
    <AuthShell
      title="Tạo tài khoản người nhà"
      description={
        <>
          Bạn cần mã mời của người bệnh. Người bệnh nhận tài khoản từ phòng
          khám. Đã có tài khoản? <Link to="/login">Đăng nhập</Link>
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

          <form.Field name="invitation_code">
            {(field) => (
              <Field>
                <FieldLabel htmlFor={field.name}>Mã mời</FieldLabel>
                <Input
                  id={field.name}
                  name={field.name}
                  autoComplete="off"
                  maxLength={40}
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(event) => field.handleChange(event.target.value)}
                  aria-invalid={Boolean(fieldErrors.invitation_code)}
                />
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.invitation_code}
                />
              </Field>
            )}
          </form.Field>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <form.Field name="first_name">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Tên</FieldLabel>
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
                  <FieldLabel htmlFor={field.name}>Họ</FieldLabel>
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
                  Tên đệm{" "}
                  <span className="font-normal text-muted-foreground">
                    (không bắt buộc)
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
                  <FieldLabel htmlFor={field.name}>
                    Giới tính sinh học
                  </FieldLabel>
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
                      <SelectValue placeholder="Chọn..." />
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
                  <FieldLabel htmlFor={field.name}>Ngày sinh</FieldLabel>
                  <Input
                    id={field.name}
                    name={field.name}
                    type="date"
                    autoComplete="bday"
                    max={today()}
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
                <FieldLabel htmlFor={field.name}>Xác nhận mật khẩu</FieldLabel>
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

          <form.Field name="accepts_terms">
            {(field) => (
              <Field>
                <AcceptTerms
                  checked={field.state.value}
                  onChange={field.handleChange}
                />
                <FieldError
                  errors={field.state.meta.errors}
                  serverError={fieldErrors.accepts_terms}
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
                    ? "Đang tạo tài khoản..."
                    : "Tạo tài khoản"}
                </Button>
              )}
            </form.Subscribe>
          </Field>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
