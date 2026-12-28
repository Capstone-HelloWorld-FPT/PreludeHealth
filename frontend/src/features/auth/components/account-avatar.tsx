import { useQuery } from "@tanstack/react-query"

import { UserAvatar } from "@/components/user-avatar"

import { authQueries } from "../api/auth"
import type { AuthUser } from "../types"

/** The signed-in user's own avatar. */
export function AccountAvatar({
  user,
  className,
}: {
  user: AuthUser
  className?: string
}) {
  const { data: image } = useQuery(authQueries.avatar(user.avatar_url))
  return <UserAvatar id={user.id} src={image} className={className} />
}
