import { useState } from "react"
import { Link, useNavigate } from "@tanstack/react-router"
import { MessageCircleIcon, Settings2Icon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { UserAvatar } from "@/components/user-avatar"
import { AccountSettingsDialog } from "@/features/account"

import { useCurrentUser, useLogout } from "../hooks/use-auth"
import { AuthShell } from "./auth-shell"

export function HomePage() {
  const navigate = useNavigate()
  const { data: user, isPending } = useCurrentUser()
  const logoutMutation = useLogout()
  const [settingsOpen, setSettingsOpen] = useState(false)

  if (isPending) {
    return (
      <AuthShell title="Home" description="Loading your account...">
        <div className="py-4 text-center text-sm text-muted-foreground">
          Loading...
        </div>
      </AuthShell>
    )
  }

  if (!user) {
    void navigate({ to: "/login" })
    return null
  }

  if (!user.profile_completed) {
    void navigate({ to: "/complete-profile" })
    return null
  }

  return (
    <AuthShell
      title={`Welcome, ${user.first_name}`}
      description={user.email ?? user.phone}
    >
      <div className="flex flex-col gap-4">
        <div className="flex justify-center">
          <UserAvatar id={user.id} src={user.avatar_url} className="size-16" />
        </div>
        <div className="rounded-xl border border-border p-4 text-sm">
          <dl className="grid grid-cols-2 gap-y-2">
            <dt className="text-muted-foreground">Full name</dt>
            <dd className="text-right font-medium">{user.full_name}</dd>
            <dt className="text-muted-foreground">Biological sex</dt>
            <dd className="text-right font-medium capitalize">
              {user.biological_sex}
            </dd>
            <dt className="text-muted-foreground">Date of birth</dt>
            <dd className="text-right font-medium">{user.date_of_birth}</dd>
          </dl>
        </div>

        <Button
          className="w-full"
          nativeButton={false}
          render={<Link to="/app" />}
        >
          <MessageCircleIcon aria-hidden />
          Chat with the guidelines
        </Button>

        <Button
          type="button"
          variant="outline"
          className="w-full"
          onClick={() => setSettingsOpen(true)}
        >
          <Settings2Icon aria-hidden />
          Settings
        </Button>
        <AccountSettingsDialog
          open={settingsOpen}
          onOpenChange={setSettingsOpen}
        />

        <Button
          type="button"
          variant="outline"
          className="w-full"
          disabled={logoutMutation.isPending}
          onClick={async () => {
            await logoutMutation.mutateAsync()
            await navigate({ to: "/login" })
          }}
        >
          {logoutMutation.isPending ? "Signing out..." : "Sign out"}
        </Button>
      </div>
    </AuthShell>
  )
}
