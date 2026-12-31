import type { ReactNode } from "react"
import { Navigate } from "@tanstack/react-router"

import { Spinner } from "@/components/ui/spinner"

import { useCurrentUser } from "../hooks/use-auth"
import type { AuthUser } from "../types"
import { IdleLock } from "./idle-lock"
import { NewTerms } from "./new-terms"

/** Shows its content to a signed-in user. Anyone else is sent to sign in. */
export function SignedIn({
  children,
}: {
  children: (user: AuthUser) => ReactNode
}) {
  const { data: user, isPending } = useCurrentUser()

  if (isPending) {
    return (
      <div className="flex min-h-svh items-center justify-center">
        <Spinner aria-label="Đang tải" />
      </div>
    )
  }

  if (!user) return <Navigate to="/login" />
  if (!user.email_verified_at) return <Navigate to="/verify-email" />

  return (
    <>
      {children(user)}
      <NewTerms />
      <IdleLock name={user.full_name} />
    </>
  )
}
