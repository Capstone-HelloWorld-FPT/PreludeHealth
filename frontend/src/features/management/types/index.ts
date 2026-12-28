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
  subject_type: "account" | "role"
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
  email: string | null
  phone: string | null
  status: "active" | "suspended"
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
  account: {
    id: number
    full_name: string
    email: string | null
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
  | "account.permission.upserted"
  | "account.permission.deleted"
  | "account.role.assigned"
  | "account.role.removed"

export interface AuditEntry {
  id: number
  action: AuditAction
  /** `null` once the account that made the change is deleted. */
  actor: { id: number; full_name: string; email: string | null } | null
  target: { type: "account" | "role"; id: number; label: string | null }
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
  /** Ids of the guidelines it amends. */
  amends: Array<number>
  /** The open revision, if any. Excluded blocks are not counted. */
  draft: {
    revision_id: number
    status: "draft" | "in_review" | "approved"
    blocks: number
    approved: number
    has_review_note: boolean
    submitted_at: string | null
    publishing: boolean
  } | null
  /** Search finds it, as long as it is in force. */
  published: boolean
}

export type RevisionStatus =
  "draft" | "in_review" | "approved" | "published" | "archived"

export interface GuidelineRevision {
  id: number
  guideline_file_id: number
  number: number
  status: RevisionStatus
  created_at: string
  created_by: string | null
  submitted_at: string | null
  submitted_by: string | null
  review_note: string | null
  review_requested_at: string | null
  review_requested_by: string | null
  blank_pages: Array<number>
  approved_at: string | null
  approved_by: string | null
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
  source_block_ids?: Array<string>
}

export interface OutlineQaIssue {
  code: string
  message: string
  page: number | null
  block_ids: Array<string>
}

export interface OutlineReport {
  blocking_errors: Array<OutlineQaIssue>
  warnings: Array<OutlineQaIssue>
  can_submit: boolean
  stats: {
    page_count: number
    extracted_pages: number
    missing_pages: number
    missing_page_numbers: Array<number>
    pending_blocks: number
    approved_blocks: number
    excluded_blocks: number
    searchable_blocks: number
    covered_blocks: number
    coverage_ratio: number
    stitched_paragraphs: number
    stitched_tables: number
    article_count: number
    chunk_count: number
    max_chunk_chars: number
  }
}

export interface GuidelineOutline {
  sections: Array<OutlineSection>
  chunks: Array<OutlineChunk>
  report: OutlineReport
  pending_blocks: number
  /** How many of the PDF's pages were never extracted. */
  missing_pages: number
  page_count: number
  blank_pages: Array<number>
}
