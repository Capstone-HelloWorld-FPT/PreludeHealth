import { useMutation } from "@tanstack/react-query"
import { Link, Navigate } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { ApiError, AuthShell, useCurrentUser } from "@/features/auth"

import { authorizeStudio, studioAuthorizePath } from "../api/studio"
import type { StudioAuthorizationRequest } from "../types"

const title = "Sign in to Prelude Studio"

export function StudioAuthorizePage({
  request,
}: {
  request: StudioAuthorizationRequest | null
}) {
  const { data: user, isPending, isError } = useCurrentUser()
  const authorize = useMutation({
    mutationFn: authorizeStudio,
    onSuccess: (callbackUrl) => window.location.replace(callbackUrl),
  })

  if (!request) {
    return (
      <AuthShell
        title={title}
        description="This link is incomplete. Start again from Prelude Studio."
      >
        {null}
      </AuthShell>
    )
  }

  if (isPending) {
    return (
      <AuthShell title={title} description="Loading your account...">
        {null}
      </AuthShell>
    )
  }

  if (isError) {
    return (
      <AuthShell
        title={title}
        description="We couldn't load your account. Please reload this page."
      >
        {null}
      </AuthShell>
    )
  }

  if (!user) {
    return (
      <Navigate
        to="/login"
        search={{ redirect: studioAuthorizePath(request) }}
        replace
      />
    )
  }

  return (
    <AuthShell
      title={title}
      description={
        <>
          Prelude Studio on this computer will act as <b>{user.email}</b>. Only
          continue if you just started signing in from the app.
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {authorize.isError ? (
          <p
            role="alert"
            className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive"
          >
            {authorize.error instanceof ApiError &&
            authorize.error.status === 403
              ? "Your account can't use Prelude Studio. Ask an administrator for access to guidelines."
              : "Unable to sign in right now. Please try again."}
          </p>
        ) : null}
        <Button
          type="button"
          className="w-full"
          disabled={authorize.isPending || authorize.isSuccess}
          onClick={() => authorize.mutate(request)}
        >
          {authorize.isPending || authorize.isSuccess
            ? "Opening Prelude Studio..."
            : "Continue"}
        </Button>
        <Button
          variant="outline"
          className="w-full"
          nativeButton={false}
          render={<Link to="/home" />}
        >
          Cancel
        </Button>
      </div>
    </AuthShell>
  )
}
