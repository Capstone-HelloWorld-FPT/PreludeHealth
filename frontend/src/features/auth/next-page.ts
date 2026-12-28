import type { AuthUser } from "./types"

/** Where someone goes after signing in, registering or verifying their email. */
export function nextPage(user: AuthUser) {
  return { to: user.email_verified_at ? "/home" : "/verify-email" } as const
}
