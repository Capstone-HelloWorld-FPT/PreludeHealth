import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ChevronDownIcon } from "lucide-react"

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
import { Spinner } from "@/components/ui/spinner"

import { formatTermsDay, termsQueries } from "../api/terms"
import type { TermsVersion } from "../api/terms"
import { FormProblem, problemOf } from "./form-problem"

/** Anybody reads it, before signing in too. Every version stays readable. */
export function TermsPage() {
  const { data: versions, error, isPending } = useQuery(termsQueries.all())
  const current = versions?.find(({ state }) => state === "in_force")
  const upcoming = versions?.filter(({ state }) => state === "upcoming") ?? []
  const past = versions?.filter(({ state }) => state === "past") ?? []

  return (
    <main className="mx-auto max-w-2xl space-y-8 px-6 py-12">
      <Link to="/" className="text-sm underline underline-offset-4">
        Prelude Health
      </Link>
      <header className="space-y-2">
        <h1 className="text-2xl font-bold tracking-tight">
          Điều khoản sử dụng
        </h1>
        {current && (
          <p className="text-sm text-muted-foreground">
            Phiên bản {current.version}, áp dụng từ{" "}
            {formatTermsDay(current.effective_on)}.
          </p>
        )}
      </header>
      {isPending && <Spinner aria-label="Đang tải" />}
      <FormProblem>{problemOf(error)}</FormProblem>
      {upcoming.map((it) => (
        <section key={it.version} className="space-y-3 rounded-xl border p-4">
          <h2 className="font-medium">
            Phiên bản {it.version} sẽ áp dụng từ{" "}
            {formatTermsDay(it.effective_on)}
          </h2>
          <Changes>{it.changes}</Changes>
          <FullText label={`Đọc toàn văn phiên bản ${it.version}`}>
            <TermsText>{it.content}</TermsText>
          </FullText>
        </section>
      ))}
      {current && <TermsText>{current.content}</TermsText>}
      {past.length > 0 && (
        <section className="space-y-3 border-t pt-6">
          <h2 className="font-medium">Các phiên bản cũ</h2>
          {past.map((it) => (
            <PastVersion key={it.version} version={it} />
          ))}
        </section>
      )}
    </main>
  )
}

function PastVersion({ version }: { version: TermsVersion }) {
  return (
    <FullText
      label={`Phiên bản ${version.version}, từ ${formatTermsDay(version.effective_on)}`}
    >
      <TermsText>{version.content}</TermsText>
    </FullText>
  )
}

/** What a version changes. Text the clinic typed, so its line breaks stay. */
export function Changes({ children }: { children: string | null }) {
  if (!children) return null
  return (
    <div className="space-y-1 text-sm">
      <p className="text-muted-foreground">Nội dung thay đổi</p>
      <p className="leading-relaxed break-words whitespace-pre-line">
        {children}
      </p>
    </div>
  )
}

function FullText({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Collapsible>
      <CollapsibleTrigger className="group flex min-h-11 items-center gap-2 rounded-lg text-left text-sm underline underline-offset-4 outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
        {label}
        <ChevronDownIcon
          aria-hidden
          className="size-4 group-data-panel-open:rotate-180"
        />
      </CollapsibleTrigger>
      <CollapsibleContent className="pt-3">{children}</CollapsibleContent>
    </Collapsible>
  )
}

function TermsText({ children }: { children: string }) {
  return (
    <div className="space-y-6">
      {children.split(/\n\s*\n/).map((paragraph, i) => {
        const [first, ...rest] = paragraph.trim().split("\n")
        return (
          <div key={i} className="space-y-1 break-words">
            {rest.length > 0 && <h3 className="font-medium">{first}</h3>}
            <p className="text-sm leading-relaxed whitespace-pre-line">
              {rest.length > 0 ? rest.join("\n") : first}
            </p>
          </div>
        )
      })}
    </div>
  )
}
