import { useForm } from "@tanstack/react-form"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { createStaff, renameUser } from "../../api/management"
import type { StaffPayload } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import type { ManagedUser } from "../../types"
import { FormFieldError, submitErrors } from "../shared/form"

const staffSchema = z.object({
  first_name: z.string().trim().min(1, "Hãy nhập tên.").max(100),
  middle_name: z.string().trim().max(100),
  last_name: z.string().trim().min(1, "Hãy nhập họ.").max(100),
  // The API checks the address itself.
  email: z.string().trim().min(1, "Hãy nhập email."),
})

const FIELDS = [
  ["last_name", "Họ"],
  ["middle_name", "Tên đệm (không bắt buộc)"],
  ["first_name", "Tên"],
  ["email", "Email"],
] as const

/** Creates a staff member's account, or corrects the name of an existing one. */
export function StaffDialog({
  user,
  open,
  onOpenChange,
}: {
  user?: ManagedUser
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{user ? "Sửa họ tên" : "Thêm nhân viên"}</DialogTitle>
          <DialogDescription>
            {user
              ? "Họ tên này hiện cho người bệnh và đồng nghiệp trong ứng dụng."
              : "Nhân viên nhận email có đường dẫn đặt mật khẩu, dùng một lần trong 24 giờ. Sau đó bạn gán vai trò cho họ."}
          </DialogDescription>
        </DialogHeader>
        <StaffForm user={user} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

/** Mounted while the dialog is open, so it always starts from the saved name. */
function StaffForm({
  user,
  onDone,
}: {
  user?: ManagedUser
  onDone: () => void
}) {
  const save = useManagementMutation({
    mutationFn: ({ email, ...name }: StaffPayload) =>
      user ? renameUser(user.id, name) : createStaff({ ...name, email }),
    success: user ? "Đã sửa họ tên" : "Đã tạo tài khoản và gửi email kích hoạt",
  })
  const form = useForm({
    defaultValues: {
      first_name: user?.first_name ?? "",
      middle_name: user?.middle_name ?? "",
      last_name: user?.last_name ?? "",
      email: user?.email ?? "",
    },
    validators: {
      onSubmit: staffSchema,
      onSubmitAsync: ({ value }) =>
        submitErrors(save.mutateAsync({ ...value, email: value.email.trim() })),
    },
    onSubmit: onDone,
  })

  return (
    <>
      <form
        id="staff-form"
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          event.stopPropagation()
          void form.handleSubmit()
        }}
      >
        <FieldGroup>
          {FIELDS.filter(([name]) => !user || name !== "email").map(
            ([name, label]) => (
              <form.Field key={name} name={name}>
                {(field) => (
                  <Field>
                    <FieldLabel htmlFor={`staff-${name}`}>{label}</FieldLabel>
                    <Input
                      id={`staff-${name}`}
                      type={name === "email" ? "email" : "text"}
                      autoComplete="off"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(event) =>
                        field.handleChange(event.target.value)
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FormFieldError errors={field.state.meta.errors} />
                  </Field>
                )}
              </form.Field>
            )
          )}
        </FieldGroup>
      </form>
      <DialogFooter>
        <form.Subscribe selector={(state) => state.isSubmitting}>
          {(isSubmitting) => (
            <Button type="submit" form="staff-form" disabled={isSubmitting}>
              {isSubmitting ? "Đang lưu…" : user ? "Lưu" : "Tạo tài khoản"}
            </Button>
          )}
        </form.Subscribe>
      </DialogFooter>
    </>
  )
}
