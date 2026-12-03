import type { BiologicalSex } from "@/features/auth"

export interface ProfilePayload {
  first_name: string
  middle_name: string | null
  last_name: string
  biological_sex: BiologicalSex
  date_of_birth: string
}

/** A presigned request the browser sends the raw file with, straight to object storage. */
export interface AvatarUpload {
  key: string
  url: string
  method: string
  headers: Record<string, string>
  max_bytes: number
}
