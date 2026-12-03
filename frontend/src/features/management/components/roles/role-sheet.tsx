import { useForm } from "@tanstack/react-form"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon, XIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"

import {
  attachRoleParent,
  deleteRolePermission,
  detachRoleParent,
  managementQueries,
  setRolePermission,
  updateRole,
} from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { FormFieldError, submitErrors } from "../shared/form"
import { GrantScope } from "../shared/grant-details"
import { NodeGrantForm } from "../shared/node-grant-form"
import { NodeList } from "../shared/node-list"
import { SheetSection } from "../shared/section"
import {
  DescriptionField,
  DisplayNameField,
  WeightField,
} from "./role-detail-fields"
import { roleDetailsSchema } from "./role-schema"
import type { Role } from "../../types"

export function RoleSheet({
  roleId,
  open,
  onOpenChange,
}: {
  roleId: number
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  // Read from the shared list so the sheet follows every refetch...
  const { data: roles = [] } = useQuery(managementQueries.roles())
  const role = roles.find(({ id }) => id === roleId)

  return (
    <Sheet open={open && !!role} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 data-[side=right]:sm:max-w-xl">
        {role && (
          <>
            <SheetHeader className="border-b">
              <SheetTitle>{role.display_name}</SheetTitle>
              <SheetDescription>
                <code>{role.name}</code> · Priority {role.weight}
                {role.is_default && " · Every account holds this role"}
              </SheetDescription>
            </SheetHeader>
            <div className="flex-1 space-y-8 overflow-y-auto p-4">
              <SheetSection title="Details">
                <RoleDetailsForm role={role} />
              </SheetSection>
              <RolePermissions role={role} />
              <RoleParents role={role} roles={roles} />
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}

function RoleDetailsForm({ role }: { role: Role }) {
  const update = useManagementMutation({
    mutationFn: (payload: Parameters<typeof updateRole>[1]) =>
      updateRole(role.id, payload),
    success: "Role saved",
  })

  const form = useForm({
    defaultValues: {
      display_name: role.display_name,
      description: role.description ?? "",
      weight: role.weight,
    },
    validators: {
      onSubmit: roleDetailsSchema,
      onSubmitAsync: ({ value }) =>
        submitErrors(
          update.mutateAsync({
            display_name: value.display_name.trim(),
            description: value.description.trim() || null,
            weight: value.weight,
          })
        ),
    },
    // The saved values become the new baseline, so "Save changes" disables again...
    onSubmit: ({ value }) => form.reset(value),
  })

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        void form.handleSubmit()
      }}
    >
      <FieldGroup>
        <form.Field name="display_name">
          {(field) => <DisplayNameField field={field} />}
        </form.Field>
        <form.Field name="description">
          {(field) => <DescriptionField field={field} />}
        </form.Field>
        <form.Field name="weight">
          {(field) => <WeightField field={field} />}
        </form.Field>
        <form.Subscribe
          selector={(state) => [state.isSubmitting, state.isDirty] as const}
        >
          {([isSubmitting, isDirty]) => (
            <Button
              type="submit"
              size="sm"
              className="justify-self-start"
              disabled={isSubmitting || !isDirty}
            >
              {isSubmitting ? "Saving…" : "Save changes"}
            </Button>
          )}
        </form.Subscribe>
      </FieldGroup>
    </form>
  )
}

function RolePermissions({ role }: { role: Role }) {
  const grant = useManagementMutation({
    mutationFn: (payload: Parameters<typeof setRolePermission>[1]) =>
      setRolePermission(role.id, payload),
    success: "Role permission updated",
  })
  const revoke = useManagementMutation({
    mutationFn: (nodeId: number) => deleteRolePermission(role.id, nodeId),
    success: "Role permission removed",
  })

  return (
    <SheetSection
      title="Permissions"
      description="Setting a permission again updates its effect and expiry."
    >
      <NodeList
        nodes={role.permissions}
        empty="This role has no permissions yet."
        removing={revoke.isPending}
        onRemove={(node) => revoke.mutate(node.id)}
      />
      <NodeGrantForm onGrant={(payload) => grant.mutateAsync(payload)} />
    </SheetSection>
  )
}

function RoleParents({ role, roles }: { role: Role; roles: Array<Role> }) {
  const names = new Map(roles.map((item) => [item.id, item.display_name]))
  const linked = new Set(role.parents.map((link) => link.parent_role_id))
  const candidates = roles.filter(
    (item) => item.id !== role.id && !linked.has(item.id)
  )

  const attach = useManagementMutation({
    mutationFn: (parentRoleId: number) =>
      attachRoleParent(role.id, parentRoleId),
    success: "Parent role added",
  })
  const detach = useManagementMutation({
    mutationFn: (linkId: number) => detachRoleParent(role.id, linkId),
    success: "Parent role removed",
  })

  const form = useForm({
    defaultValues: { parent_role_id: "" },
    validators: {
      onSubmitAsync: ({ value }) =>
        value.parent_role_id
          ? submitErrors(attach.mutateAsync(Number(value.parent_role_id)))
          : { fields: { parent_role_id: "Choose a role." } },
    },
    onSubmit: () => form.reset(),
  })

  return (
    <SheetSection
      title="Inheritance"
      description={`${role.display_name} gets every permission of its parent roles.`}
    >
      {role.parents.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Doesn't inherit from any role yet.
        </p>
      ) : (
        <ul className="divide-y rounded-xl border">
          {role.parents.map((link) => (
            <li key={link.id} className="flex items-start gap-3 px-3 py-2.5">
              <div className="min-w-0 flex-1 space-y-1">
                <p className="font-medium">
                  {names.get(link.parent_role_id) ?? `#${link.parent_role_id}`}
                </p>
                <GrantScope
                  context={link.context}
                  expiresAt={link.expires_at}
                />
              </div>
              <Button
                variant="action"
                size="icon-sm"
                aria-label={`Stop inheriting from ${names.get(link.parent_role_id) ?? ""}`}
                disabled={detach.isPending}
                onClick={() => detach.mutate(link.id)}
              >
                <XIcon aria-hidden />
              </Button>
            </li>
          ))}
        </ul>
      )}

      <form
        noValidate
        className="flex flex-wrap items-end gap-3 rounded-xl border bg-muted/30 p-3"
        onSubmit={(event) => {
          event.preventDefault()
          event.stopPropagation()
          void form.handleSubmit()
        }}
      >
        <form.Field name="parent_role_id">
          {(field) => (
            <Field className="min-w-48 flex-1">
              <FieldLabel htmlFor="parent-role">Parent role</FieldLabel>
              <NativeSelect
                id="parent-role"
                className="w-full"
                value={field.state.value}
                onChange={(event) => field.handleChange(event.target.value)}
                aria-invalid={field.state.meta.errors.length > 0}
              >
                <NativeSelectOption value="">Choose a role…</NativeSelectOption>
                {candidates.map((candidate) => (
                  <NativeSelectOption
                    key={candidate.id}
                    value={String(candidate.id)}
                  >
                    {candidate.display_name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <FormFieldError errors={field.state.meta.errors} />
            </Field>
          )}
        </form.Field>
        <form.Subscribe selector={(state) => state.isSubmitting}>
          {(isSubmitting) => (
            <Button
              type="submit"
              size="sm"
              disabled={isSubmitting || candidates.length === 0}
            >
              <PlusIcon aria-hidden />
              {isSubmitting ? "Saving…" : "Add"}
            </Button>
          )}
        </form.Subscribe>
      </form>
    </SheetSection>
  )
}
