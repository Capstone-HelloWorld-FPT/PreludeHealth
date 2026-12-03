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
  node: z.string().min(1, "Choose a permission."),
  effect: z.enum(["allow", "deny"]),
  expires_at: z
    .string()
    .refine(
      (value) => !value || new Date(value) > new Date(),
      "The expiry must be in the future."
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
            <FieldLabel htmlFor="grant-node">Permission</FieldLabel>
            <NativeSelect
              id="grant-node"
              className="w-full"
              value={field.state.value}
              onChange={(event) => field.handleChange(event.target.value)}
              aria-invalid={field.state.meta.errors.length > 0}
            >
              <NativeSelectOption value="">
                Choose a permission…
              </NativeSelectOption>
              {catalog && (
                <NativeSelectOption value={catalog.super_wildcard}>
                  * · Every permission
                </NativeSelectOption>
              )}
              {catalog?.modules.map((module) => (
                <NativeSelectOptGroup key={module.key} label={module.label}>
                  <NativeSelectOption value={module.wildcard}>
                    {module.wildcard} · Every permission in the module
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
              Expires{" "}
              <span className="font-normal text-muted-foreground">
                (optional)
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
            <FieldLabel htmlFor="grant-effect">Effect</FieldLabel>
            <NativeSelect
              id="grant-effect"
              className="w-full"
              value={field.state.value}
              onChange={(event) =>
                field.handleChange(event.target.value as "allow" | "deny")
              }
            >
              <NativeSelectOption value="allow">Allow</NativeSelectOption>
              <NativeSelectOption value="deny">Deny</NativeSelectOption>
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
            {isSubmitting ? "Saving…" : "Add permission"}
          </Button>
        )}
      </form.Subscribe>
    </form>
  )
}
