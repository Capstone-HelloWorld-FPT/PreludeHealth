import { useRef } from "react"
import { gsap } from "gsap"
import { useGSAP } from "@gsap/react"

import { AsciiRehab } from "./ascii-rehab"
import { conditionIcons } from "./condition-icons"
import { FeatureCards } from "./feature-cards"
import { PathwayExplorer } from "./pathway-explorer"
import { ReaderCells } from "./reader-cells"
import { SectionNav } from "./section-nav"
import { SiteFooter } from "@/components/layout/site-footer"
import { SiteHeader } from "@/components/layout/site-header"
import { cn } from "@/lib/utils"

gsap.registerPlugin(useGSAP)

// Cover tones for the pathway shelf, picked to sit together like a publisher's list.
const covers = [
  { condition: "Stroke", tone: "bg-cite text-white" },
  { condition: "Knee replacement", tone: "bg-ink text-white" },
  { condition: "Hip fracture", tone: "bg-spark text-ink" },
  { condition: "Low back pain", tone: "bg-cite-wash text-ink" },
  { condition: "Spinal cord injury", tone: "bg-[#0b5c61] text-white" },
  { condition: "Parkinson's disease", tone: "bg-spark-wash text-ink" },
] as const

const sections = [
  { id: "pathway", label: "Care pathways" },
  { id: "conditions", label: "Conditions" },
  { id: "readers", label: "Readers" },
]

export function LandingPage() {
  const hero = useRef<HTMLElement>(null)

  useGSAP(
    () => {
      const mm = gsap.matchMedia()
      mm.add("(prefers-reduced-motion: no-preference)", () => {
        gsap.from("[data-intro]", {
          autoAlpha: 0,
          y: 18,
          duration: 0.9,
          ease: "power3.out",
          stagger: 0.08,
        })
      })
    },
    { scope: hero }
  )

  return (
    <div id="top" className="min-h-svh">
      <SiteHeader />

      {/* The page sits in one framed column, ruled on both sides. */}
      <div className="mx-auto max-w-[1200px] border-x border-rule">
        <main className="divide-y divide-rule">
          <section ref={hero}>
            <div className="px-6 pt-20 pb-16 sm:px-10 lg:pt-28 lg:pb-20">
              <h1
                data-intro
                className="max-w-[18ch] text-4xl leading-[1.08] tracking-[-0.035em] text-balance sm:text-5xl lg:text-[3.5rem]"
              >
                Prelude helps you understand your recovery.
              </h1>
              <div className="mt-10 max-w-[56ch] space-y-5 text-lg leading-relaxed text-graphite">
                <p data-intro>
                  Ask anything about rehabilitation and get{" "}
                  <InlineLink href="#readers">clear answers</InlineLink>{" "}
                  grounded in clinical guidelines.
                </p>
                <p data-intro>
                  Follow a{" "}
                  <InlineLink href="#conditions">care pathway</InlineLink> to
                  see where you are and what comes next.
                </p>
              </div>
            </div>

            <AsciiRehab className="relative h-[380px] overflow-hidden sm:h-[480px] lg:h-[580px]" />
          </section>

          <section>
            <FeatureCards />
          </section>

          {/* Below the fold: a sticky section index beside the content, as on laravel.com. */}
          <div className="grid lg:grid-cols-[200px_minmax(0,1fr)]">
            <aside className="hidden border-r border-rule lg:block">
              <SectionNav sections={sections} />
            </aside>

            <div className="divide-y divide-rule">
              <section
                id="pathway"
                className="scroll-mt-20 px-6 py-20 sm:px-10"
              >
                <Lead title="Care pathways.">
                  Seven stages from diagnosis to follow-up, with evidence at
                  every step.
                </Lead>
                <div className="mt-14">
                  <PathwayExplorer />
                </div>
              </section>

              <section
                id="conditions"
                className="scroll-mt-20 px-6 py-20 sm:px-10"
              >
                <Lead title="Conditions.">
                  Pathways for the conditions people most often recover from.
                </Lead>
                <ul className="mt-14 grid grid-cols-2 gap-5 sm:grid-cols-3">
                  {covers.map((cover) => {
                    const ConditionIcon = conditionIcons[cover.condition]
                    return (
                      <li key={cover.condition}>
                        <a
                          href="#pathway"
                          className={cn(
                            "flex aspect-[3/2] flex-col justify-between p-5 transition-transform duration-300 hover:-translate-y-1 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-4 focus-visible:outline-none motion-reduce:transition-none",
                            cover.tone
                          )}
                        >
                          <span className="text-2xl leading-[1.05] tracking-[-0.03em]">
                            {cover.condition}
                          </span>
                          <span className="flex items-end justify-between">
                            <span className="text-xs font-medium">Pathway</span>
                            <ConditionIcon />
                          </span>
                        </a>
                      </li>
                    )
                  })}
                </ul>
              </section>

              <section id="readers" className="scroll-mt-20">
                <div className="px-6 pt-20 pb-14 sm:px-10">
                  <Lead title="Built for every reader.">
                    The same evidence, explained at the right depth for you.
                  </Lead>
                </div>
                <ReaderCells />
              </section>
            </div>
          </div>
        </main>

        <SiteFooter />
      </div>
    </div>
  )
}

function InlineLink({
  href,
  children,
}: {
  href: string
  children: React.ReactNode
}) {
  return (
    <a
      href={href}
      className="text-ink underline decoration-ink/30 underline-offset-[5px] transition-colors hover:decoration-ink"
    >
      {children}
    </a>
  )
}

/** Laravel-style lead: a dark statement followed by a muted explanation. */
function Lead({
  title,
  children,
}: {
  title: string
  children: React.ReactNode
}) {
  return (
    <h2 className="max-w-[40ch] text-2xl leading-snug tracking-[-0.02em] sm:text-3xl">
      {title} <span className="text-graphite">{children}</span>
    </h2>
  )
}
