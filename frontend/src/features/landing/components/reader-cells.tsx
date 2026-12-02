import { ChevronRight } from "lucide-react"

const readers = [
  {
    title: "For patients",
    text: "Understand your rehabilitation in plain words.",
    tools: [
      "Ask in your own words",
      "Follow your care pathway",
      "Mark stages you've done",
    ],
    link: { label: "Browse care pathways", href: "#conditions" },
  },
  {
    title: "For caregivers",
    text: "Learn how to support recovery at home.",
    tools: [
      "Terms explained simply",
      "Goals and how to help",
      "Sources behind each answer",
    ],
    link: { label: "See the stroke pathway", href: "#pathway" },
  },
  {
    title: "For clinicians",
    text: "Search guideline knowledge and trace every answer.",
    tools: [
      "Natural-language search",
      "Evidence chain",
      "Compare assessments and goals",
    ],
    link: { label: "Browse care pathways", href: "#conditions" },
  },
  {
    title: "For students",
    text: "See how rehabilitation concepts connect.",
    tools: [
      "Concept lookup",
      "Pathway visualisation",
      "Evidence for each stage",
    ],
    link: { label: "See the stroke pathway", href: "#pathway" },
  },
]

/** Four ruled cells, edge to edge, like the feature row above. */
export function ReaderCells() {
  return (
    <ul className="grid gap-px border-t border-rule bg-rule md:grid-cols-2">
      {readers.map((reader) => (
        <li
          key={reader.title}
          className="flex flex-col bg-background px-6 py-12 sm:px-10 sm:py-14"
        >
          <h3 className="text-2xl tracking-[-0.02em]">{reader.title}</h3>
          <p className="mt-2 text-lg text-graphite">{reader.text}</p>
          <ul className="mt-8 space-y-3">
            {reader.tools.map((tool) => (
              <li key={tool} className="flex items-center gap-3 text-[17px]">
                <span aria-hidden className="size-3 shrink-0 bg-cite" />
                {tool}
              </li>
            ))}
          </ul>
          <a
            href={reader.link.href}
            className="group mt-auto inline-flex w-fit items-center gap-1 pt-10 underline-offset-4 hover:underline"
          >
            {reader.link.label}
            <ChevronRight
              aria-hidden
              className="size-4 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none"
            />
          </a>
        </li>
      ))}
    </ul>
  )
}
