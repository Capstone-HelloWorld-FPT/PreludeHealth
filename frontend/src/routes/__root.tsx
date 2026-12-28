import type { QueryClient } from "@tanstack/react-query"
import { ReactQueryDevtoolsPanel } from "@tanstack/react-query-devtools"
import {
  HeadContent,
  Link,
  Outlet,
  createRootRouteWithContext,
} from "@tanstack/react-router"
import { TanStackRouterDevtoolsPanel } from "@tanstack/react-router-devtools"
import { TanStackDevtools } from "@tanstack/react-devtools"

import { Button } from "@/components/ui/button"
import { site } from "@/lib/site"

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()(
  {
    head: () => ({ meta: [{ title: site.name }] }),
    component: Root,
    notFoundComponent: NotFound,
  }
)

function Root() {
  return (
    <>
      <HeadContent />
      <Outlet />
      <TanStackDevtools
        config={{ position: "bottom-right" }}
        plugins={[
          {
            name: "TanStack Router",
            render: <TanStackRouterDevtoolsPanel />,
          },
          { name: "TanStack Query", render: <ReactQueryDevtoolsPanel /> },
        ]}
      />
    </>
  )
}

function NotFound() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-4">
      {/* React hoists this into <head>: missing pages stay out of search results. */}
      <meta name="robots" content="noindex" />
      <h1 className="text-2xl font-semibold">404 — Không tìm thấy trang</h1>
      <Button nativeButton={false} render={<Link to="/" />}>
        Về trang chủ
      </Button>
    </main>
  )
}
