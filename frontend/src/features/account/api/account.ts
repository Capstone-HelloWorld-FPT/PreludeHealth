import { apiFetch } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import type { AvatarUpload } from "../types"

export const AVATAR_MAX_BYTES = 5 * 1024 * 1024
export const AVATAR_ACCEPT =
  "image/jpeg,image/png,image/webp,image/gif,image/bmp"

export class AvatarUploadError extends Error {
  override name = "AvatarUploadError"
}

/** Uploads the cropped JPEG straight to storage with a presigned URL, then makes it the avatar. */
export async function uploadAvatar(file: File) {
  if (file.size > AVATAR_MAX_BYTES) {
    throw new AvatarUploadError("The image may not be larger than 5 MB.")
  }

  const upload = await apiFetch<AvatarUpload>("/api/profile/avatar-uploads", {
    method: "POST",
    body: JSON.stringify({ extension: "jpg" }),
  })

  // No cookies: the signature authorizes this request, and storage is another origin.
  const response = await fetch(upload.upload_url, {
    method: "PUT",
    body: file,
    credentials: "omit",
  }).catch(() => null)

  if (!response?.ok) {
    throw new AvatarUploadError("The upload failed. Please try again.")
  }

  return apiFetch<{ account: AuthUser }>("/api/profile/avatar", {
    method: "PUT",
    body: JSON.stringify({ object_key: upload.object_key }),
  })
}

export async function removeAvatar() {
  return apiFetch<void>("/api/profile/avatar", { method: "DELETE" })
}
