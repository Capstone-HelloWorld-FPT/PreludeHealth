export type BiologicalSex = "male" | "female" | "intersex"

export interface AuthUser {
  id: number
  first_name: string
  middle_name: string | null
  last_name: string
  full_name: string
  biological_sex: BiologicalSex | null
  date_of_birth: string | null
  email: string | null
  phone: string | null
  email_verified: boolean
  profile_completed: boolean
  /** Same-origin `/api/profile/avatar?v=…`; the image is private, so never cache it elsewhere. */
  avatar_url: string | null
}

export interface RegisterPayload {
  first_name: string
  middle_name: string | null
  last_name: string
  biological_sex: BiologicalSex
  date_of_birth: string
  email: string
  password: string
  password_confirmation: string
}

export interface LoginPayload {
  email: string
  password: string
}

export interface VerifyEmailPayload {
  email: string
  code: string
}

export interface CompleteProfilePayload {
  first_name: string
  middle_name: string | null
  last_name: string
  biological_sex: BiologicalSex
  date_of_birth: string
}

export interface ApiErrorBody {
  message?: string
  code?: string
  email?: string
  errors?: Record<string, Array<string>>
}
