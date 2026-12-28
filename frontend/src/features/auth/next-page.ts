import type { AuthUser } from "./types"

/** Where someone goes after signing in, or after finishing a step of signing up. */
export function nextPage(user: AuthUser) {
  if (!user.email_verified_at) {
    return { to: "/verify-email", search: { email: user.email } } as const
  }
  return {
    to: user.has_completed_profile ? "/home" : "/complete-profile",
  } as const
}
