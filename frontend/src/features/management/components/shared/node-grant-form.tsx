import { useForm } from "@tanstack/react-form"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"
import { z } from "zod"

import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  NativeSelect,
  NativeSelectOptGroup,
  NativeSelectOption,
} from "@/components/ui/native-select"

import { managementQueries } from "../../api/management"
import { FormFieldError, submitErrors } from "./form"
import { toInstant } from "./format"
import type { NodeGrantPayload } from "../../types"

const grantSchema = z.object({
  node: z.string().min(1, "Chọn một quyền."),
  effect: z.enum(["allow", "deny"]),
  expires_at: z
    .string()
    .refine(
      (value) => !value || new Date(value) > new Date(),
      "Thời điểm hết hạn phải ở tương lai."
    ),
})

/** Adds a permission node (exact or wildcard) to a user or a role. */
export function NodeGrantForm({
  onGrant,
}: {
  onGrant: (payload: NodeGrantPayload) => Promise<unknown>
}) {
  const { data: catalog } = useQuery(managementQueries.catalog())

  const form = useForm({
    defaultValues: {
      node: "",
      effect: "allow" as "allow" | "deny",
      expires_at: "",
    },
    validators: {
      onSubmit: grantSchema,
      onSubmitAsync: ({ value }) =>
        submitErrors(
          onGrant({
            node: value.node,
            allowed: value.effect === "allow",
            expires_at: toInstant(value.expires_at),
          })
        ),
    },
    onSubmit: () => form.reset(),
  })

  return (
    <form
      noValidate
      className="grid gap-3 rounded-xl border bg-muted/30 p-3 sm:grid-cols-[minmax(0,1fr)_8rem]"
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        void form.handleSubmit()
      }}
    >
      <form.Field name="node">
        {(field) => (
          <Field className="sm:col-span-2">
            <FieldLabel htmlFor="grant-node">Quyền</FieldLabel>
            <NativeSelect
              id="grant-node"
              className="w-full"
              value={field.state.value}
              onChange={(event) => field.handleChange(event.target.value)}
              aria-invalid={field.state.meta.errors.length > 0}
            >
              <NativeSelectOption value="">Chọn một quyền…</NativeSelectOption>
              {catalog && (
                <NativeSelectOption value={catalog.super_wildcard}>
                  * · Mọi quyền
                </NativeSelectOption>
              )}
              {catalog?.modules.map((module) => (
                <NativeSelectOptGroup key={module.key} label={module.label}>
                  <NativeSelectOption value={module.wildcard}>
                    {module.wildcard} · Mọi quyền trong nhóm
                  </NativeSelectOption>
                  {module.permissions.map((permission) => (
                    <NativeSelectOption
                      key={permission.node}
                      value={permission.node}
                    >
                      {permission.node} · {permission.label}
                    </NativeSelectOption>
                  ))}
                </NativeSelectOptGroup>
              ))}
            </NativeSelect>
            <FormFieldError errors={field.state.meta.errors} />
          </Field>
        )}
      </form.Field>

      <form.Field name="expires_at">
        {(field) => (
          <Field>
            <FieldLabel htmlFor="grant-expires">
              Hết hạn{" "}
              <span className="font-normal text-muted-foreground">
                (không bắt buộc)
              </span>
            </FieldLabel>
            <Input
              id="grant-expires"
              type="datetime-local"
              value={field.state.value}
              onChange={(event) => field.handleChange(event.target.value)}
              aria-invalid={field.state.meta.errors.length > 0}
            />
            <FormFieldError errors={field.state.meta.errors} />
          </Field>
        )}
      </form.Field>

      <form.Field name="effect">
        {(field) => (
          <Field>
            <FieldLabel htmlFor="grant-effect">Hiệu lực</FieldLabel>
            <NativeSelect
              id="grant-effect"
              className="w-full"
              value={field.state.value}
              onChange={(event) =>
                field.handleChange(event.target.value as "allow" | "deny")
              }
            >
              <NativeSelectOption value="allow">Cho phép</NativeSelectOption>
              <NativeSelectOption value="deny">Từ chối</NativeSelectOption>
            </NativeSelect>
          </Field>
        )}
      </form.Field>

      <form.Subscribe selector={(state) => state.isSubmitting}>
        {(isSubmitting) => (
          <Button
            type="submit"
            size="sm"
            className="justify-self-start sm:col-span-2"
            disabled={isSubmitting}
          >
            <PlusIcon aria-hidden />
            {isSubmitting ? "Đang lưu…" : "Thêm quyền"}
          </Button>
        )}
      </form.Subscribe>
    </form>
  )
}
