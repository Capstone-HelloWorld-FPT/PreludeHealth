import { useRef, useState } from "react"

import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { UserAvatar } from "@/components/user-avatar"
import { ApiError } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { AVATAR_ACCEPT, AvatarUploadError } from "../api/account"
import { useRemoveAvatar, useUploadAvatar } from "../hooks/use-account"
import { AvatarCropper } from "./avatar-cropper"
import { SettingsRow } from "./settings-row"

export function AvatarEditor({ user }: { user: AuthUser }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [source, setSource] = useState<{ url: string; name: string } | null>(
    null
  )
  const upload = useUploadAvatar()
  const remove = useRemoveAvatar()
  const isBusy = upload.isPending || remove.isPending
  const error = upload.error ?? remove.error

  const closeCropper = () => {
    if (source) URL.revokeObjectURL(source.url)
    setSource(null)
  }

  return (
    <SettingsRow label="Profile photo">
      <div className="flex items-center gap-4">
        <div className="relative">
          <UserAvatar id={user.id} src={user.avatar_url} className="size-12" />
          {isBusy ? (
            <div className="absolute inset-0 grid place-items-center rounded-full bg-background/70">
              <Spinner className="size-4" />
            </div>
          ) : null}
        </div>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{user.full_name}</p>
          <p className="truncate text-sm text-muted-foreground">
            {user.email ?? user.phone}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={isBusy}
            onClick={() => inputRef.current?.click()}
          >
            {upload.isPending
              ? "Uploading..."
              : user.avatar_url
                ? "Change"
                : "Upload"}
          </Button>
          {user.avatar_url ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-destructive hover:text-destructive"
              disabled={isBusy}
              onClick={() => {
                upload.reset()
                remove.mutate()
              }}
            >
              Remove
            </Button>
          ) : null}
        </div>
      </div>

      <input
        ref={inputRef}
        type="file"
        accept={AVATAR_ACCEPT}
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={(event) => {
          const file = event.target.files?.[0]
          // Clear it so choosing the same file again still fires a change...
          event.target.value = ""
          if (file) {
            remove.reset()
            upload.reset()
            setSource({ url: URL.createObjectURL(file), name: file.name })
          }
        }}
      />

      <AvatarCropper
        key={source?.url}
        source={source}
        onCancel={closeCropper}
        onCropped={(file) => {
          closeCropper()
          upload.mutate(file)
        }}
      />

      {error ? (
        <p role="alert" className="mt-3 text-sm text-destructive">
          {avatarErrorMessage(error)}
        </p>
      ) : (
        <p className="mt-3 text-sm text-muted-foreground">
          Only accepts JPG, PNG, WebP, GIF or BMP.
        </p>
      )}
    </SettingsRow>
  )
}

function avatarErrorMessage(error: Error) {
  if (error instanceof ApiError && error.errors) {
    const first = Object.values(error.errors).flat().at(0)
    if (first) return first
  }
  if (error instanceof AvatarUploadError || error instanceof ApiError) {
    return error.message
  }
  return "Unable to update your photo right now. Please try again."
}
