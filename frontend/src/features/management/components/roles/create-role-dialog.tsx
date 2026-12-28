import { useState } from "react"
import { useForm } from "@tanstack/react-form"
import { PlusIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { createRole } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { FormFieldError, submitErrors } from "../shared/form"
import {
  DescriptionField,
  DisplayNameField,
  WeightField,
} from "./role-detail-fields"
import { newRoleSchema } from "./role-schema"

const EMPTY_ROLE = { name: "", label: "", description: "", weight: 0 }

export function CreateRoleDialog() {
  const [open, setOpen] = useState(false)
  const create = useManagementMutation({
    mutationFn: createRole,
    success: "Đã tạo vai trò",
  })

  const form = useForm({
    defaultValues: EMPTY_ROLE,
    validators: {
      onSubmit: newRoleSchema,
      onSubmitAsync: ({ value }) =>
        submitErrors(
          create.mutateAsync({
            name: value.name.trim().toLowerCase(),
            label: value.label.trim(),
            description: value.description.trim(),
            weight: value.weight,
          })
        ),
    },
    onSubmit: () => {
      form.reset()
      setOpen(false)
    },
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) form.reset()
      }}
    >
      <DialogTrigger render={<Button size="sm" />}>
        <PlusIcon aria-hidden />
        Tạo vai trò
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Tạo vai trò</DialogTitle>
          <DialogDescription>
            Vai trò gom các quyền để bạn cấp cho nhiều người dùng cùng lúc.
          </DialogDescription>
        </DialogHeader>

        <form
          id="create-role"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            event.stopPropagation()
            void form.handleSubmit()
          }}
        >
          <FieldGroup>
            <form.Field name="name">
              {(field) => (
                <Field>
                  <FieldLabel htmlFor={field.name}>Mã</FieldLabel>
                  <Input
                    id={field.name}
                    placeholder="Ví dụ: doctor, head_nurse"
                    className="font-mono"
                    autoComplete="off"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(event) => field.handleChange(event.target.value)}
                    aria-invalid={field.state.meta.errors.length > 0}
                  />
                  <FormFieldError errors={field.state.meta.errors} />
                </Field>
              )}
            </form.Field>
            <form.Field name="label">
              {(field) => <DisplayNameField field={field} />}
            </form.Field>
            <form.Field name="description">
              {(field) => <DescriptionField field={field} />}
            </form.Field>
            <form.Field name="weight">
              {(field) => <WeightField field={field} />}
            </form.Field>
          </FieldGroup>
        </form>

        <DialogFooter>
          <form.Subscribe selector={(state) => state.isSubmitting}>
            {(isSubmitting) => (
              <Button type="submit" form="create-role" disabled={isSubmitting}>
                {isSubmitting ? "Đang tạo…" : "Tạo vai trò"}
              </Button>
            )}
          </form.Subscribe>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
