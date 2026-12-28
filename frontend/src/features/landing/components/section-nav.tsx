import { useEffect, useState } from "react"

import { cn } from "@/lib/utils"

export type NavSection = { id: string; label: string }

/** Sticky in-page navigation that marks the section currently in view. */
export function SectionNav({ sections }: { sections: Array<NavSection> }) {
  const [current, setCurrent] = useState(sections[0].id)

  useEffect(() => {
    // A thin band across the upper middle of the viewport decides which section is "current".
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries.find((entry) => entry.isIntersecting)
        if (visible) setCurrent(visible.target.id)
      },
      { rootMargin: "-35% 0px -60% 0px" }
    )
    sections.forEach(({ id }) => {
      const element = document.getElementById(id)
      if (element) observer.observe(element)
    })
    return () => observer.disconnect()
  }, [sections])

  return (
    <nav aria-label="Trong trang này" className="sticky top-[68px] py-20">
      <ul className="space-y-1">
        {sections.map(({ id, label }) => (
          <li key={id}>
            <a
              href={`#${id}`}
              aria-current={current === id ? "location" : undefined}
              className={cn(
                "relative block py-1.5 pl-8 text-[15px] transition-colors hover:text-ink focus-visible:text-ink focus-visible:outline-none",
                current === id ? "text-ink" : "text-graphite"
              )}
            >
              {current === id && (
                <span
                  aria-hidden
                  className="absolute inset-y-0 left-[-1px] w-0.5 bg-ink"
                />
              )}
              {label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}
