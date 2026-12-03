import type { ReactNode } from "react"
import { Link } from "@tanstack/react-router"

import { StrideSymbol } from "@/components/layout/wordmark"
import { FieldDescription } from "@/components/ui/field"

interface AuthShellProps {
  title: string
  description: ReactNode
  children: ReactNode
  footer?: ReactNode
}

export function AuthShell({
  title,
  description,
  children,
  footer,
}: AuthShellProps) {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-6 bg-background p-6 md:p-10">
      <div className="flex w-full max-w-[400px] flex-col gap-6">
        <div className="flex flex-col items-center gap-2 text-center">
          <Link
            to="/"
            className="flex flex-col items-center gap-2 font-medium text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
          >
            <div className="flex size-12 items-center justify-center rounded-lg">
              <StrideSymbol className="size-12" />
            </div>
            <span className="sr-only">Prelude Health</span>
          </Link>
          <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
          <FieldDescription>{description}</FieldDescription>
        </div>

        <div className="[&_[data-slot=button]]:h-10 [&_[data-slot=input]]:h-10 [&_[data-slot=input]]:px-3.5 [&_[data-slot=select-trigger]]:h-10 [&_[data-slot=select-trigger]]:px-3.5">
          {children}
        </div>

        {footer ? (
          <FieldDescription className="px-6 text-center">
            {footer}
          </FieldDescription>
        ) : null}
      </div>
    </main>
  )
}
