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
  subject_type: "user" | "role"
  subject_id: number
  node: string
  allowed: boolean
  context: PermissionContext
  expires_at: string | null
  created_at: string
}

export interface RoleParentLink {
  id: number
  role_id: number
  parent_role_id: number
  context: PermissionContext
  expires_at: string | null
}

export interface Role {
  id: number
  name: string
  display_name: string
  description: string | null
  weight: number
  /** The `user` role: every account holds it implicitly, and it can't be deleted or assigned. */
  is_default: boolean
  created_at: string
  parents: Array<RoleParentLink>
  permissions: Array<PermissionNode>
}

export interface RoleSummary {
  id: number
  name: string
  display_name: string
  weight: number
}

export interface ManagedUser {
  id: number
  full_name: string
  email: string
  email_verified: boolean
  /** Listed in the server's SUPER_ADMINS: every permission, and read-only here. */
  is_super_admin: boolean
  created_at: string
  roles: Array<RoleSummary>
}

/** A role the user holds; `id` is the membership's own id. */
export interface Membership {
  id: number
  role_id: number
  name: string
  display_name: string
  weight: number
  context: PermissionContext
  expires_at: string | null
}

export type DecisionSource =
  | { type: "super_admin" }
  | { type: "direct_user" }
  | { type: "role"; name: string; weight: number }

export interface PermissionDecision {
  node: string
  allowed: boolean
  matched_pattern: string | null
  source: DecisionSource | null
  expires_at: string | null
}

export interface UserAccess {
  user: {
    id: number
    full_name: string
    email: string
    is_super_admin: boolean
  }
  roles: Array<Membership>
  direct_permissions: Array<PermissionNode>
  effective_permissions: Array<PermissionDecision>
}

export interface NodeGrantPayload {
  node: string
  allowed: boolean
  expires_at: string | null
}

export interface RolePayload {
  name: string
  display_name: string
  description: string | null
  weight: number
}

export type RoleUpdatePayload = Omit<RolePayload, "name">

export type AuditAction =
  | "role.created"
  | "role.updated"
  | "role.deleted"
  | "role.permission.upserted"
  | "role.permission.deleted"
  | "role.parent.attached"
  | "role.parent.detached"
  | "user.permission.upserted"
  | "user.permission.deleted"
  | "user.role.assigned"
  | "user.role.removed"

export interface AuditEntry {
  id: number
  action: AuditAction
  /** `null` once the account that made the change is deleted. */
  actor: { id: number; full_name: string; email: string } | null
  target: { type: "user" | "role"; id: number; label: string | null }
  metadata: Record<string, unknown>
  created_at: string
}

export interface AuditLog {
  entries: Array<AuditEntry>
  /** The API returns at most this many of the newest entries. */
  limit: number
}

export type GuidelineKind = "treatment" | "procedure"

export type GuidelineValidity = "upcoming" | "in_force" | "replaced"

export interface Guideline {
  id: number
  document_number: string
  title: string
  kind: GuidelineKind
  /** Dates are `YYYY-MM-DD`. */
  issued_on: string
  effective_on: string
  validity: GuidelineValidity
  /** Ids of the guidelines it replaces. */
  replaces: Array<number>
  /** The open revision, if any. Excluded blocks are not counted. */
  draft: {
    revision_id: number
    /** `approved` once its review is closed. */
    status: "draft" | "approved"
    blocks: number
    approved: number
  } | null
  /** Search finds it, as long as it is in force. */
  published: boolean
}

export type RevisionStatus = "draft" | "approved" | "published" | "archived"

export interface GuidelineRevision {
  id: number
  number: number
  status: RevisionStatus
  created_at: string
  created_by: string
  approved_at: string | null
  approved_by: string
  published_at: string | null
  /** Being prepared for search, in the background. */
  publishing: boolean
  publish_error: string | null
  chunks: number
  embedded_chunks: number
}

export interface GuidelineDetails {
  guideline: Guideline
  /** Newest first, without discarded ones. */
  revisions: Array<GuidelineRevision>
}

export interface OutlineSection {
  /** Index of the section it is in; a parent always comes first. */
  parent: number | null
  level: number
  kind: "front_matter" | "article" | "section" | "references" | "appendix"
  title: string
  first_page: number
  last_page: number
}

export interface OutlineChunk {
  /** Index of its section. */
  section: number
  heading: string
  content: string
  first_page: number
  last_page: number
}

export interface GuidelineOutline {
  sections: Array<OutlineSection>
  chunks: Array<OutlineChunk>
  pending_blocks: number
  /** How many of the PDF's pages were never extracted. */
  missing_pages: number
  page_count: number
}

export interface GuidelinePassage {
  /** What the answer cites, such as `[1]`. */
  number: number
  document_number: string
  title: string
  heading: string
  content: string
  first_page: number
  last_page: number
  file_id: number
}

export interface GuidelineAnswer {
  status: "answered" | "not_found" | "unavailable"
  answer: string | null
  passages: Array<GuidelinePassage>
}

export interface GuidelinePayload {
  document_number: string
  title: string
  kind: GuidelineKind
  issued_on: string
  /** `null` when it takes effect once issued. */
  effective_on: string | null
  replaces: Array<number>
}
