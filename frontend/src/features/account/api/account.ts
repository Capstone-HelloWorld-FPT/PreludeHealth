import { apiFetch } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import type { AvatarUpload, ProfilePayload } from "../types"

export const AVATAR_MAX_BYTES = 5 * 1024 * 1024
export const AVATAR_ACCEPT =
  "image/jpeg,image/png,image/webp,image/gif,image/bmp"

export class AvatarUploadError extends Error {
  override name = "AvatarUploadError"
}

export async function updateProfile(payload: ProfilePayload) {
  return apiFetch<{ account: AuthUser }>("/api/profile", {
    method: "PATCH",
    body: JSON.stringify(payload),
  })
}

/**
 * Asks the API for a presigned URL, uploads the file straight to storage, then
 * has the API check and re-encode it into the avatar.
 */
export async function uploadAvatar(file: File) {
  if (file.size > AVATAR_MAX_BYTES) {
    throw new AvatarUploadError("The image may not be larger than 5 MB.")
  }

  const upload = await apiFetch<AvatarUpload>("/api/profile/avatar-uploads", {
    method: "POST",
  })

  // No cookies: the signature authorizes this request, and storage is another origin.
  const response = await fetch(upload.url, {
    method: upload.method,
    headers: upload.headers,
    body: file,
    credentials: "omit",
  }).catch(() => null)

  if (!response?.ok) {
    throw new AvatarUploadError("The upload failed. Please try again.")
  }

  return apiFetch<{ account: AuthUser }>("/api/profile/avatar", {
    method: "PUT",
    body: JSON.stringify({ key: upload.key }),
  })
}

export async function removeAvatar() {
  return apiFetch<void>("/api/profile/avatar", { method: "DELETE" })
}
