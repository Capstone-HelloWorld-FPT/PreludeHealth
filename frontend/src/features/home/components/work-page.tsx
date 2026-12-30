import type { ReactNode } from "react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Toaster } from "@/components/ui/sonner"
import { SignedIn } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { useAccess } from "../api/home"
import type { Access } from "../types"
import { GroupNote } from "./group"
import { HomeHeader } from "./home-header"

type Content = (access: Access, user: AuthUser) => ReactNode
type PageTitle = string | ((permissions: Array<string>) => string)

/** A page of the clinic's daily work: the coloured band with every area, and one centred column under it. */
export function WorkPage({
  title,
  needs,
  children,
}: {
  /** The home page greets instead. */
  title?: PageTitle
  /** Any one of these permissions opens the page. */
  needs?: Array<string>
  children: Content
}) {
  return (
    <SignedIn>
      {(user) => (
        <>
          <Page user={user} title={title} needs={needs}>
            {children}
          </Page>
          <Toaster position="bottom-right" />
        </>
      )}
    </SignedIn>
  )
}

function Page({
  user,
  title,
  needs,
  children,
}: {
  user: AuthUser
  title?: PageTitle
  needs?: Array<string>
  children: Content
}) {
  const { data: access, isError, refetch } = useAccess()
  const permissions = access?.nodes ?? []
  const shownTitle = typeof title === "function" ? title(permissions) : title
  const mayOpen = !needs || needs.some((node) => access?.nodes.includes(node))

  return (
    <div className="min-h-svh pb-16">
      <HomeHeader user={user} permissions={permissions} title={shownTitle} />
      <main className="mx-auto max-w-4xl px-3 sm:px-6">
        {access && mayOpen ? (
          children(access, user)
        ) : (
          <div className="mt-8">
            {access ? (
              <EmptyState title="Tài khoản của bạn không có quyền mở trang này." />
            ) : isError ? (
              <GroupNote
                isAlert
                action={
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => void refetch()}
                  >
                    Thử lại
                  </Button>
                }
              >
                Không tải được trang này.
              </GroupNote>
            ) : (
              <Skeleton className="h-9 w-full" />
            )}
          </div>
        )}
      </main>
    </div>
  )
}
