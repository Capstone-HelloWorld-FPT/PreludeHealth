import { useForm } from "@tanstack/react-form"
import { useQuery } from "@tanstack/react-query"
import { CheckIcon, CrownIcon, MinusIcon, PlusIcon, XIcon } from "lucide-react"
import { z } from "zod"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { Skeleton } from "@/components/ui/skeleton"

import {
  assignUserRole,
  deleteUserPermission,
  managementQueries,
  removeUserRole,
  setUserPermission,
} from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { ClinicRoleSection } from "./clinic-role-form"
import { FormFieldError, submitErrors } from "../shared/form"
import { toInstant } from "../shared/format"
import { GrantScope } from "../shared/grant-details"
import { NodeGrantForm } from "../shared/node-grant-form"
import { NodeList } from "../shared/node-list"
import { QueryError } from "../shared/query-state"
import { SheetBody, SheetSection } from "../shared/section"
import { UserAvatar } from "@/components/user-avatar"
import type {
  ManagedUser,
  Membership,
  PermissionDecision,
  UserAccess,
} from "../../types"

export function UserAccessSheet({
  user,
  open,
  onOpenChange,
}: {
  user: ManagedUser
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const access = useQuery({
    ...managementQueries.userAccess(user.id),
    enabled: open,
  })

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 data-[side=right]:sm:max-w-xl">
        <SheetHeader className="border-b">
          <div className="flex items-center gap-3">
            <UserAvatar id={user.id} className="size-9" />
            <div className="min-w-0">
              <SheetTitle>{user.full_name}</SheetTitle>
              <SheetDescription className="truncate">
                {user.email}
              </SheetDescription>
            </div>
          </div>
        </SheetHeader>

        <SheetBody>
          {access.isPending ? (
            <div className="space-y-3" aria-hidden>
              {Array.from({ length: 6 }, (_, index) => (
                <Skeleton key={index} className="h-10 w-full" />
              ))}
            </div>
          ) : access.isError ? (
            <QueryError
              error={access.error}
              forbidden="Your account isn't allowed to view this user's permissions."
              fallback="Couldn't load this user's permissions."
            />
          ) : (
            <AccessDetails userId={user.id} access={access.data} />
          )}
        </SheetBody>
      </SheetContent>
    </Sheet>
  )
}

function AccessDetails({
  userId,
  access,
}: {
  userId: number
  access: UserAccess
}) {
  return (
    <>
      {access.account.is_super_admin ? (
        <SuperAdminNotice access={access} />
      ) : (
        <EditableAccess userId={userId} access={access} />
      )}
      <ClinicRoleSection userId={userId} />
    </>
  )
}

function SuperAdminNotice({ access }: { access: UserAccess }) {
  return (
    <>
      <Alert>
        <CrownIcon aria-hidden />
        <AlertTitle>Super admin</AlertTitle>
        <AlertDescription>
          This user is listed in SUPER_ADMINS on the server, so they hold every
          permission and nobody can change their roles or permissions here. To
          revoke it, remove their email from SUPER_ADMINS and restart the
          server.
        </AlertDescription>
      </Alert>

      <SheetSection
        title="Effective permissions"
        description="How each permission finally resolves, system-wide."
      >
        <EffectivePermissions decisions={access.decisions} />
      </SheetSection>
    </>
  )
}

function EditableAccess({
  userId,
  access,
}: {
  userId: number
  access: UserAccess
}) {
  const removeRole = useManagementMutation({
    mutationFn: (membership: Membership) =>
      removeUserRole(userId, membership.id),
    success: "Role removed",
  })
  const grant = useManagementMutation({
    mutationFn: (payload: Parameters<typeof setUserPermission>[1]) =>
      setUserPermission(userId, payload),
    success: "User permission updated",
  })
  const revoke = useManagementMutation({
    mutationFn: (nodeId: number) => deleteUserPermission(userId, nodeId),
    success: "User permission removed",
  })

  return (
    <>
      <SheetSection
        title="Roles"
        description="The user gets every permission of a role and of its parent roles. Besides the roles below, every account holds the default role."
      >
        <MembershipList
          memberships={access.roles}
          removing={removeRole.isPending}
          onRemove={(membership) => removeRole.mutate(membership)}
        />
        <AssignRoleForm userId={userId} memberships={access.roles} />
      </SheetSection>

      <SheetSection
        title="User permissions"
        description="Set directly on the user, and always win over permissions from roles."
      >
        <NodeList
          nodes={access.direct_permissions}
          empty="No user permissions yet."
          removing={revoke.isPending}
          onRemove={(node) => revoke.mutate(node.id)}
        />
        <NodeGrantForm onGrant={(payload) => grant.mutateAsync(payload)} />
      </SheetSection>

      <SheetSection
        title="Effective permissions"
        description="How each permission finally resolves, system-wide."
      >
        <EffectivePermissions decisions={access.decisions} />
      </SheetSection>
    </>
  )
}

function MembershipList({
  memberships,
  removing,
  onRemove,
}: {
  memberships: Array<Membership>
  removing: boolean
  onRemove: (membership: Membership) => void
}) {
  if (memberships.length === 0) {
    return <p className="text-sm text-muted-foreground">No roles yet.</p>
  }

  return (
    <ul className="divide-y rounded-xl border">
      {memberships.map((membership) => (
        <li key={membership.id} className="flex items-start gap-3 px-3 py-2.5">
          <div className="min-w-0 flex-1 space-y-1">
            <p className="font-medium">{membership.role.label}</p>
            <p className="text-xs text-muted-foreground">
              <code>{membership.role.name}</code> · Priority{" "}
              {membership.role.weight}
            </p>
            <GrantScope
              context={membership.context}
              expiresAt={membership.expires_at}
            />
          </div>
          <Button
            variant="action"
            size="icon-sm"
            aria-label={`Remove role ${membership.role.label}`}
            disabled={removing}
            onClick={() => onRemove(membership)}
          >
            <XIcon aria-hidden />
          </Button>
        </li>
      ))}
    </ul>
  )
}

const assignSchema = z.object({
  role_id: z.string().min(1, "Choose a role."),
  expires_at: z
    .string()
    .refine(
      (value) => !value || new Date(value) > new Date(),
      "The expiry must be in the future."
    ),
})

function AssignRoleForm({
  userId,
  memberships,
}: {
  userId: number
  memberships: Array<Membership>
}) {
  const { data: roles = [] } = useQuery(managementQueries.roles())
  const assign = useManagementMutation({
    mutationFn: (payload: Parameters<typeof assignUserRole>[1]) =>
      assignUserRole(userId, payload),
    success: "Role assigned",
  })

  // Only global memberships are managed here, so hide roles already held globally...
  const heldGlobally = new Set(
    memberships
      .filter((membership) => Object.keys(membership.context).length === 0)
      .map((membership) => membership.role.id)
  )
  const assignable = roles.filter(
    (role) => !role.is_default && !heldGlobally.has(role.id)
  )

  const form = useForm({
    defaultValues: { role_id: "", expires_at: "" },
    validators: {
      onSubmit: assignSchema,
      onSubmitAsync: ({ value }) =>
        submitErrors(
          assign.mutateAsync({
            role_id: Number(value.role_id),
            expires_at: toInstant(value.expires_at),
          })
        ),
    },
    onSubmit: () => form.reset(),
  })

  return (
    <form
      noValidate
      className="grid gap-3 rounded-xl border bg-muted/30 p-3 sm:grid-cols-2"
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        void form.handleSubmit()
      }}
    >
      <form.Field name="role_id">
        {(field) => (
          <Field>
            <FieldLabel htmlFor="assign-role">Role</FieldLabel>
            <NativeSelect
              id="assign-role"
              className="w-full"
              value={field.state.value}
              onChange={(event) => field.handleChange(event.target.value)}
              aria-invalid={field.state.meta.errors.length > 0}
            >
              <NativeSelectOption value="">Choose a role…</NativeSelectOption>
              {assignable.map((role) => (
                <NativeSelectOption key={role.id} value={String(role.id)}>
                  {role.label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <FormFieldError errors={field.state.meta.errors} />
          </Field>
        )}
      </form.Field>

      <form.Field name="expires_at">
        {(field) => (
          <Field>
            <FieldLabel htmlFor="assign-expires">
              Expires{" "}
              <span className="font-normal text-muted-foreground">
                (optional)
              </span>
            </FieldLabel>
            <Input
              id="assign-expires"
              type="datetime-local"
              value={field.state.value}
              onChange={(event) => field.handleChange(event.target.value)}
              aria-invalid={field.state.meta.errors.length > 0}
            />
            <FormFieldError errors={field.state.meta.errors} />
          </Field>
        )}
      </form.Field>

      <form.Subscribe selector={(state) => state.isSubmitting}>
        {(isSubmitting) => (
          <Button
            type="submit"
            size="sm"
            className="justify-self-start sm:col-span-2"
            disabled={isSubmitting || assignable.length === 0}
          >
            <PlusIcon aria-hidden />
            {isSubmitting ? "Saving…" : "Assign role"}
          </Button>
        )}
      </form.Subscribe>
    </form>
  )
}

function EffectivePermissions({
  decisions,
}: {
  decisions: Array<PermissionDecision>
}) {
  const { data: catalog } = useQuery(managementQueries.catalog())
  const byNode = new Map(decisions.map((decision) => [decision.node, decision]))

  return (
    <div className="space-y-4">
      {catalog?.modules.map((module) => (
        <div key={module.key} className="overflow-hidden rounded-xl border">
          <p className="border-b bg-muted/40 px-3 py-2 text-xs font-medium text-muted-foreground">
            {module.label}
          </p>
          <ul className="divide-y">
            {module.permissions.map((permission) => {
              const decision = byNode.get(permission.node)
              return (
                <li
                  key={permission.node}
                  className="flex items-center gap-3 px-3 py-2"
                >
                  {decision?.allowed ? (
                    <CheckIcon
                      aria-label="Allowed"
                      className="size-4 shrink-0 text-spark"
                    />
                  ) : (
                    <MinusIcon
                      aria-label="Not allowed"
                      className="size-4 shrink-0 text-muted-foreground"
                    />
                  )}
                  <span className="min-w-0 flex-1 truncate">
                    {permission.label}
                  </span>
                  <span className="shrink-0 text-xs text-muted-foreground">
                    {decision ? sourceLabel(decision) : "—"}
                  </span>
                </li>
              )
            })}
          </ul>
        </div>
      ))}
    </div>
  )
}

function sourceLabel(decision: PermissionDecision) {
  const via = decision.matched_pattern ? ` · ${decision.matched_pattern}` : ""

  switch (decision.source?.type) {
    case "super_admin":
      return "Super admin"
    case "direct_account":
      return `User permission${via}`
    case "role":
      return `Role ${decision.source.name}${via}`
    default:
      return "Denied by default"
  }
}
