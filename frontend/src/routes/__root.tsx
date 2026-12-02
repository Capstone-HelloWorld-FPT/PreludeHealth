import type { QueryClient } from "@tanstack/react-query"
import { ReactQueryDevtoolsPanel } from "@tanstack/react-query-devtools"
import {
  HeadContent,
  Link,
  Scripts,
  createRootRouteWithContext,
} from "@tanstack/react-router"
import { TanStackRouterDevtoolsPanel } from "@tanstack/react-router-devtools"
import { TanStackDevtools } from "@tanstack/react-devtools"

import { Button } from "@/components/ui/button"
import { site } from "@/lib/site"
import appCss from "@/styles.css?url"

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()(
  {
    head: () => ({
      meta: [
        { charSet: "utf-8" },
        { name: "viewport", content: "width=device-width, initial-scale=1" },
        { title: site.name },
        { name: "theme-color", content: site.themeColor },
      ],
      links: [
        { rel: "stylesheet", href: appCss },
        // Bump ?v= when the logo changes: browsers cache favicons hard.
        { rel: "icon", href: "/favicon.ico?v=2", sizes: "48x48" },
        { rel: "icon", type: "image/svg+xml", href: "/favicon.svg?v=2" },
        { rel: "apple-touch-icon", href: "/apple-touch-icon.png" },
        { rel: "manifest", href: "/site.webmanifest" },
      ],
    }),
    notFoundComponent: NotFound,
    shellComponent: RootDocument,
  }
)

function RootDocument({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <head>
        <HeadContent />
      </head>
      <body className="min-h-svh bg-background text-foreground">
        {children}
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
        <Scripts />
      </body>
    </html>
  )
}

function NotFound() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-4">
      {/* React hoists this into <head>: missing pages stay out of search results. */}
      <meta name="robots" content="noindex" />
      <h1 className="text-2xl font-semibold">404 — Page not found</h1>
      <Button nativeButton={false} render={<Link to="/" />}>
        Back to home
      </Button>
    </main>
  )
}
