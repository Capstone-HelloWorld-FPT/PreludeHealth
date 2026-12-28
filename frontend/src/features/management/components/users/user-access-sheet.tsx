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
              forbidden="Tài khoản của bạn không có quyền xem quyền của người dùng này."
              fallback="Không thể tải quyền của người dùng này."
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
        <AlertTitle>Quản trị viên cấp cao</AlertTitle>
        <AlertDescription>
          Người dùng này nằm trong SUPER_ADMINS trên máy chủ nên có toàn bộ
          quyền và không thể đổi vai trò hay quyền tại đây. Để thu hồi, hãy xóa
          email khỏi SUPER_ADMINS rồi khởi động lại máy chủ.
        </AlertDescription>
      </Alert>

      <SheetSection
        title="Quyền hiệu lực"
        description="Kết quả áp dụng cuối cùng của từng quyền trên toàn hệ thống."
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
    success: "Đã xóa vai trò",
  })
  const grant = useManagementMutation({
    mutationFn: (payload: Parameters<typeof setUserPermission>[1]) =>
      setUserPermission(userId, payload),
    success: "Đã cập nhật quyền người dùng",
  })
  const revoke = useManagementMutation({
    mutationFn: (nodeId: number) => deleteUserPermission(userId, nodeId),
    success: "Đã xóa quyền người dùng",
  })

  return (
    <>
      <SheetSection
        title="Vai trò"
        description="Người dùng nhận toàn bộ quyền của vai trò và các vai trò kế thừa. Ngoài các vai trò bên dưới, mọi tài khoản đều có vai trò mặc định."
      >
        <MembershipList
          memberships={access.roles}
          removing={removeRole.isPending}
          onRemove={(membership) => removeRole.mutate(membership)}
        />
        <AssignRoleForm userId={userId} memberships={access.roles} />
      </SheetSection>

      <SheetSection
        title="Quyền trực tiếp"
        description="Đặt trực tiếp cho người dùng, luôn được ưu tiên hơn quyền từ vai trò."
      >
        <NodeList
          nodes={access.direct_permissions}
          empty="Chưa có quyền trực tiếp nào."
          removing={revoke.isPending}
          onRemove={(node) => revoke.mutate(node.id)}
        />
        <NodeGrantForm onGrant={(payload) => grant.mutateAsync(payload)} />
      </SheetSection>

      <SheetSection
        title="Quyền hiệu lực"
        description="Kết quả áp dụng cuối cùng của từng quyền trên toàn hệ thống."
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
    return <p className="text-sm text-muted-foreground">Chưa có vai trò nào.</p>
  }

  return (
    <ul className="divide-y rounded-xl border">
      {memberships.map((membership) => (
        <li key={membership.id} className="flex items-start gap-3 px-3 py-2.5">
          <div className="min-w-0 flex-1 space-y-1">
            <p className="font-medium">{membership.role.label}</p>
            <p className="text-xs text-muted-foreground">
              <code>{membership.role.name}</code> · Độ ưu tiên{" "}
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
            aria-label={`Xóa vai trò ${membership.role.label}`}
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
  role_id: z.string().min(1, "Chọn một vai trò."),
  expires_at: z
    .string()
    .refine(
      (value) => !value || new Date(value) > new Date(),
      "Thời điểm hết hạn phải ở tương lai."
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
    success: "Đã gán vai trò",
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
            <FieldLabel htmlFor="assign-role">Vai trò</FieldLabel>
            <NativeSelect
              id="assign-role"
              className="w-full"
              value={field.state.value}
              onChange={(event) => field.handleChange(event.target.value)}
              aria-invalid={field.state.meta.errors.length > 0}
            >
              <NativeSelectOption value="">
                Chọn một vai trò…
              </NativeSelectOption>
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
              Hết hạn{" "}
              <span className="font-normal text-muted-foreground">
                (không bắt buộc)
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
            {isSubmitting ? "Đang lưu…" : "Gán vai trò"}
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
                      aria-label="Được phép"
                      className="size-4 shrink-0 text-spark"
                    />
                  ) : (
                    <MinusIcon
                      aria-label="Không được phép"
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
      return "Quản trị viên cấp cao"
    case "direct_account":
      return `Quyền trực tiếp${via}`
    case "role":
      return `Vai trò ${decision.source.name}${via}`
    default:
      return "Mặc định từ chối"
  }
}
