/** Where the browser sends the raw file, straight to object storage. */
export interface AvatarUpload {
  object_key: string
  upload_url: string
  expires_at: string
}
