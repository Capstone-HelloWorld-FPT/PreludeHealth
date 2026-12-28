import type { AuthUser } from "@/features/auth"

/** Key/value scope of a grant, such as `{ clinic_id: "2" }`. Empty means global. */
export type PermissionContext = Record<string, string>

export interface PermissionDefinition {
  node: string
  module: string
  label: string
  description: string
  sensitive: boolean
}

export interface PermissionModule {
  key: string
  label: string
  wildcard: string
  permissions: Array<PermissionDefinition>
}

export interface PermissionCatalog {
  super_wildcard: string
  modules: Array<PermissionModule>
}

/** A permission node set on a user or a role: an exact node or a wildcard. */
export interface PermissionNode {
  id: number
  node: string
  allowed: boolean
  context: PermissionContext
  expires_at?: string
}

export interface RoleParentLink {
  id: number
  parent_role_id: number
  context: PermissionContext
  expires_at?: string
}

export interface RoleSummary {
  id: number
  name: string
  label: string
  description?: string
  weight: number
  /** Every account holds this role implicitly, and it can't be deleted or assigned. */
  is_default: boolean
  created_at: string
}

export interface Role extends RoleSummary {
  parents: Array<RoleParentLink>
  permissions: Array<PermissionNode>
}

export interface ManagedUser extends AuthUser {
  /** Listed in the server's SUPER_ADMINS: every permission, and read-only here. */
  is_super_admin: boolean
  roles: Array<RoleSummary>
}

/** A role the user holds; `id` is the membership's own id. */
export interface Membership {
  id: number
  role: RoleSummary
  context: PermissionContext
  expires_at?: string
}

export type DecisionSource =
  | { type: "super_admin" }
  | { type: "direct_account" }
  | { type: "role"; name: string; weight: number }

export interface PermissionDecision {
  node: string
  allowed: boolean
  matched_pattern: string | null
  source: DecisionSource | null
  expires_at: string | null
}

export interface UserAccess {
  account: ManagedUser
  roles: Array<Membership>
  direct_permissions: Array<PermissionNode>
  decisions: Array<PermissionDecision>
}

export interface NodeGrantPayload {
  node: string
  allowed: boolean
  expires_at?: string
}

export interface RolePayload {
  name: string
  label: string
  /** Empty clears it. */
  description: string
  weight: number
}

export type RoleUpdatePayload = Omit<RolePayload, "name">

export interface AuditEntry {
  id: string
  /** Such as `role.created`; the server may add more. */
  action: string
  result: "allowed" | "denied"
  /** Missing once the account that did it is deleted. */
  actor?: { id: number; full_name: string; email: string }
  entity_type?: string
  entity_id?: string
  /** The name of the account or role it changed, while that exists. */
  target?: string
  metadata: Record<string, unknown>
  occurred_at: string
}

export interface AuditLog {
  logs: Array<AuditEntry>
  /** The API returns at most this many of the newest entries. */
  limit: number
}
