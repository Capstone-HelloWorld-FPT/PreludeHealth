import { useRef, useState } from "react"
import { gsap } from "gsap"
import { useGSAP } from "@gsap/react"
import { ChevronRight } from "lucide-react"

import { cn } from "@/lib/utils"

gsap.registerPlugin(useGSAP)

const stages = [
  {
    name: "Tình trạng sức khỏe",
    detail: "Đột quỵ, sáu tuần trước",
    note: "Bán cầu não trái",
  },
  {
    name: "Hạn chế chức năng",
    detail: "Chưa vững khi đứng",
    note: "Cần hỗ trợ để đứng",
  },
  {
    name: "Lượng giá",
    detail: "Thang điểm thăng bằng Berg",
    note: "38/56 điểm",
  },
  {
    name: "Mục tiêu",
    detail: "Tự đi lại trong nhà",
    note: "10 mét, không dụng cụ",
  },
  {
    name: "Can thiệp",
    detail: "Tập thăng bằng và dáng đi",
    note: "Ba buổi tập mỗi tuần",
  },
  {
    name: "Theo dõi",
    detail: "Lượng giá lại mỗi hai tuần",
    note: "Từ 38 lên 49 điểm",
  },
  {
    name: "Tái khám",
    detail: "Đặt mục tiêu tiếp theo",
    note: "Tiếp theo: đi lại ngoài trời",
  },
]

const line = {
  fill: "none",
  stroke: "#fff",
  strokeWidth: 2.5,
  strokeLinecap: "round",
  strokeLinejoin: "round",
} as const
const faint = { ...line, strokeOpacity: 0.3 }
const mono = { fontFamily: "ui-monospace, monospace", fontSize: 10 }

// Berg scores at each two-weekly reassessment, out of 56.
const scores = [38, 42, 46, 49]

/** One drawing per stage, centred on the left half of the figure. */
const drawings = [
  // Health condition: a brain with the affected area marked.
  <g key="condition">
    <path
      transform="translate(80 110) scale(2.5)"
      d="M24 11c-2.5-3.5-8.5-3.5-10.5.5-4 0-6.5 3.5-5.5 7-3 2-3 7 0 9-1 4 1.5 8 5.5 8 2 3.5 7.5 4 10.5.5 3 3.5 8.5 3 10.5-.5 4 0 6.5-4 5.5-8 3-2 3-7 0-9 1-3.5-1.5-7-5.5-7-2-4-8-4-10.5-.5zM24 11v24.5"
      {...line}
      strokeWidth={1}
    />
    <circle cx="112" cy="150" r="11" fill="#fff" />
    <circle cx="112" cy="150" r="20" {...faint} />
  </g>,
  // Functional limitation: a standing figure that sways.
  <g key="limitation">
    <circle cx="140" cy="116" r="11" {...line} />
    <path
      d="M140 128v56M140 184l-14 46M140 184l14 46M140 144l-22 26M140 144l22 26"
      {...line}
    />
    <path
      d="M96 120c-14 30-14 70 0 100M184 120c14 30 14 70 0 100"
      {...faint}
      strokeDasharray="4 7"
    />
  </g>,
  // Assessment: the Berg score on a gauge.
  <g key="assessment">
    <path
      d="M70 215a70 70 0 0 1 140 0"
      {...faint}
      strokeWidth={10}
      strokeLinecap="butt"
    />
    <path
      d="M70 215a70 70 0 0 1 107.5-59.1"
      {...line}
      strokeWidth={10}
      strokeLinecap="butt"
    />
    <text
      x="140"
      y="208"
      fill="#fff"
      fontSize="40"
      textAnchor="middle"
      letterSpacing="-1"
    >
      38
    </text>
    <text
      x="140"
      y="236"
      fill="#fff"
      fillOpacity="0.7"
      textAnchor="middle"
      {...mono}
    >
      BERG / 56
    </text>
  </g>,
  // Goal: a target.
  <g key="goal">
    <circle cx="150" cy="168" r="58" {...faint} />
    <circle cx="150" cy="168" r="38" {...faint} />
    <circle cx="150" cy="168" r="18" {...line} />
    <circle cx="150" cy="168" r="6" fill="#fff" />
    <path d="M74 236l70-62M144 174h-16M144 174v16" {...line} />
  </g>,
  // Intervention: steps taken along the parallel bars.
  <g key="intervention">
    <path d="M50 230h180" {...faint} />
    <path d="M60 128h160M68 128v102M212 128v102" {...line} />
    <circle cx="148" cy="104" r="10" {...line} />
    <path
      d="M148 115v58M148 136l-22-8M148 136l20-8M148 173l-18 56M148 173l14 28 10 28"
      {...line}
    />
    {[0, 1, 2].map((i) => (
      <rect
        key={i}
        x={78 + i * 16}
        y={i % 2 ? 222 : 216}
        width="12"
        height="6"
        rx="3"
        fill="#fff"
        fillOpacity={0.25 + i * 0.15}
      />
    ))}
  </g>,
  // Monitoring: the score at each reassessment.
  <g key="monitoring">
    <path d="M62 230h156" {...faint} />
    {scores.map((score, i) => {
      const height = (score / 56) * 120
      return (
        <g key={score}>
          <rect
            x={72 + i * 38}
            y={230 - height}
            width="24"
            height={height}
            fill="#fff"
            fillOpacity={0.4 + i * 0.2}
          />
          <text
            x={84 + i * 38}
            y="246"
            fill="#fff"
            fillOpacity="0.7"
            textAnchor="middle"
            {...mono}
          >
            T{i * 2}
          </text>
        </g>
      )
    })}
  </g>,
  // Follow-up: one goal met, the next one set.
  <g key="follow-up">
    <circle cx="106" cy="172" r="34" {...line} />
    <path d="M92 172l10 10 18-20" {...line} />
    <path d="M150 172h26M168 164l8 8-8 8" {...line} />
    <circle cx="206" cy="172" r="22" {...line} strokeDasharray="5 6" />
    <path d="M206 164v16M198 172h16" {...line} />
  </g>,
]

export function PathwayExplorer() {
  const [active, setActive] = useState(2)
  const figure = useRef<SVGSVGElement>(null)
  const stage = stages[active]

  // Bring in the new stage drawing whenever the reader picks a stage.
  useGSAP(
    () => {
      const mm = gsap.matchMedia()
      mm.add("(prefers-reduced-motion: no-preference)", () => {
        gsap.from("[data-stage]", {
          autoAlpha: 0,
          y: 10,
          duration: 0.45,
          ease: "power3.out",
        })
      })
    },
    { scope: figure, dependencies: [active] }
  )

  return (
    <div className="grid gap-12 lg:grid-cols-2 lg:items-center">
      <figure>
        <figcaption className="flex items-center gap-2 font-mono text-sm text-graphite">
          <span
            aria-hidden
            className="size-3 border border-graphite bg-ink/80"
          />
          FIG.01
        </figcaption>
        <svg
          ref={figure}
          viewBox="0 0 480 300"
          role="img"
          aria-label={`Lộ trình đột quỵ, giai đoạn ${active + 1}/7: ${stage.name}, ${stage.detail}`}
          className="mt-4 w-full bg-cite"
        >
          <g stroke="#fff" strokeOpacity="0.16" fill="none">
            <rect x="24" y="24" width="432" height="252" />
            <line x1="24" y1="80" x2="456" y2="80" />
            <line x1="248" y1="80" x2="248" y2="250" />
            <line x1="24" y1="250" x2="456" y2="250" />
          </g>
          <text x="40" y="64" fill="#fff" fontSize="34" letterSpacing="-1">
            Đột quỵ
          </text>
          <text
            x="440"
            y="46"
            fill="#fff"
            fillOpacity="0.7"
            textAnchor="end"
            {...mono}
          >
            PRELUDE.PATHWAY
          </text>
          <text
            x="440"
            y="60"
            fill="#fff"
            fillOpacity="0.7"
            textAnchor="end"
            {...mono}
          >
            GIAI ĐOẠN {String(active + 1).padStart(2, "0")}/07
          </text>

          <g key={active} data-stage>
            {drawings[active]}
            <text
              x="268"
              y="140"
              fill="#fff"
              fontSize="18"
              letterSpacing="-0.3"
            >
              {stage.name}
            </text>
            <text x="268" y="166" fill="#fff" fillOpacity="0.85" fontSize="13">
              {stage.detail}
            </text>
            <text x="268" y="186" fill="#fff" fillOpacity="0.6" fontSize="13">
              {stage.note}
            </text>
          </g>

          {/* Progress through the seven stages. */}
          {stages.map((s, i) => (
            <rect
              key={s.name}
              x={40 + i * 58}
              y="260"
              width="52"
              height="4"
              fill="#fff"
              fillOpacity={i <= active ? 1 : 0.25}
              style={{ transition: "fill-opacity 300ms" }}
            />
          ))}
        </svg>
      </figure>

      <ol className="divide-y divide-rule">
        {stages.map((item, i) => (
          <li key={item.name}>
            <button
              type="button"
              aria-pressed={i === active}
              onMouseEnter={() => setActive(i)}
              onFocus={() => setActive(i)}
              onClick={() => setActive(i)}
              className="group grid w-full grid-cols-[2.5rem_1fr_auto] items-center gap-x-4 gap-y-0.5 py-4 text-left focus-visible:outline-none"
            >
              <span
                className={cn(
                  "font-mono text-sm tabular-nums transition-colors",
                  i === active ? "text-cite" : "text-graphite"
                )}
              >
                {String(i + 1).padStart(2, "0")}
              </span>
              <span className="text-lg group-focus-visible:underline group-focus-visible:underline-offset-4">
                {item.name}
              </span>
              <span className="col-start-2 text-graphite">{item.detail}</span>
              <ChevronRight
                aria-hidden
                className={cn(
                  "col-start-3 row-span-2 row-start-1 size-4 transition-transform motion-reduce:transition-none",
                  i === active ? "translate-x-0.5 text-ink" : "text-graphite"
                )}
              />
            </button>
          </li>
        ))}
      </ol>
    </div>
  )
}
