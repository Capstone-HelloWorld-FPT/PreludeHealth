export type BiologicalSex = "male" | "female" | "intersex"

/** The API leaves out optional fields that have no value. */
export interface AuthUser {
  id: number
  first_name: string
  middle_name?: string
  last_name: string
  full_name: string
  email: string
  email_verified_at?: string
  biological_sex?: BiologicalSex
  /** YYYY-MM-DD */
  date_of_birth?: string
  /** Same-origin `/api/profile/avatar?v=…`, which needs the access token: show it with `AccountAvatar`. */
  avatar_url?: string
  status: "active" | "suspended"
  created_at: string
}

/** The refresh token comes beside it, in an HttpOnly cookie. */
export interface Session {
  access_token: string
  expires_at: string
  account: AuthUser
}

export interface RegisterPayload {
  first_name: string
  middle_name?: string
  last_name: string
  biological_sex: BiologicalSex
  /** YYYY-MM-DD */
  date_of_birth: string
  email: string
  password: string
  /** From the patient. */
  invitation_code: string
  accepts_terms: boolean
}

export interface LoginPayload {
  email: string
  password: string
}

export interface VerifyEmailPayload {
  email: string
  code: string
}

export interface ProfilePayload {
  first_name: string
  /** Empty clears it. */
  middle_name: string
  last_name: string
  biological_sex: BiologicalSex
  date_of_birth: string
}

/** RFC 9457 problem details, as the API reports every error. */
export interface ProblemDetails {
  title?: string
  detail?: string
  code?: string
  errors?: Array<{ message?: string; location?: string }>
}
