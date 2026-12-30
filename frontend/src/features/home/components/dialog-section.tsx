import { useId } from "react"
import type { ReactNode } from "react"

export function DialogSection({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="space-y-2 border-t pt-3">
      <h3 id={id} className="font-semibold">
        {title}
      </h3>
      {children}
    </section>
  )
}

export function AnswerBox({ children }: { children: ReactNode }) {
  const id = useId()
  return (
    <section
      aria-labelledby={id}
      className="space-y-2 rounded-lg border-2 border-lagoon/60 bg-muted/40 p-3"
    >
      <h3 id={id} className="font-semibold">
        Phòng khám trả lời bạn
      </h3>
      {children}
    </section>
  )
}
