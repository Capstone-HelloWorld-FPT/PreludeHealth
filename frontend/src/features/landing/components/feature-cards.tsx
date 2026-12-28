// Flat icons: ink outlines, white fills, one cobalt accent to match links and buttons.
const ink = "var(--ink)"
const blue = "var(--cite)"
const stroke = { stroke: ink, strokeWidth: 4, strokeLinejoin: "round" } as const

/** A question bubble answered by a source document. */
function AskIllustration() {
  return (
    <svg viewBox="0 0 128 120" className="h-full w-full" aria-hidden>
      <rect
        x="10"
        y="14"
        width="80"
        height="58"
        rx="12"
        fill="#fff"
        {...stroke}
      />
      <path d="M30 72 L24 94 L48 72" fill="#fff" {...stroke} />
      <path d="M26 34 H74 M26 48 H58" {...stroke} strokeLinecap="round" />
      <path d="M72 50 H106 L118 62 V108 H72 Z" fill={blue} />
      <path d="M106 50 V62 H118" fill="none" stroke="#fff" strokeWidth="3" />
      <path
        d="M82 74 H106 M82 84 H106 M82 94 H96"
        stroke="#fff"
        strokeWidth="4"
        strokeLinecap="round"
      />
    </svg>
  )
}

/** Steps climbing to a goal flag: done, current, next. */
function PathwayIllustration() {
  return (
    <svg viewBox="0 0 128 120" className="h-full w-full" aria-hidden>
      <path d="M14 100 H46 V66 H78 V32 H104" fill="none" {...stroke} />
      <circle cx="22" cy="100" r="8" fill={ink} />
      <circle cx="54" cy="66" r="11" fill={blue} />
      <circle cx="86" cy="32" r="8" fill="#fff" {...stroke} />
      <path d="M108 34 V6" {...stroke} strokeLinecap="round" />
      <path d="M110 7 L126 13 L110 19 Z" fill={blue} />
    </svg>
  )
}

/** A clinician and a patient: one body of knowledge, different readers. */
function ReadersIllustration() {
  return (
    <svg viewBox="0 0 128 120" className="h-full w-full" aria-hidden>
      <path d="M12 108 A30 30 0 0 1 72 108 Z" fill={ink} />
      <circle cx="42" cy="58" r="17" fill="#fff" {...stroke} />
      <path
        d="M36 96 H48 M42 90 V102"
        stroke="#fff"
        strokeWidth="4"
        strokeLinecap="round"
      />
      <path d="M58 112 A27 27 0 0 1 112 112 Z" fill={blue} />
      <circle cx="85" cy="68" r="15" fill="#fff" {...stroke} />
    </svg>
  )
}

const features = [
  {
    title: "Đặt câu hỏi.",
    text: "Câu trả lời về quá trình hồi phục, dựa trên hướng dẫn chuyên môn.",
    href: "#readers",
    Illustration: AskIllustration,
  },
  {
    title: "Theo dõi lộ trình.",
    text: "Biết bạn đang ở đâu và bước tiếp theo là gì, theo từng giai đoạn.",
    href: "#pathway",
    Illustration: PathwayIllustration,
  },
  {
    title: "Viết dành cho bạn.",
    text: "Người bệnh, người nhà, bác sĩ và sinh viên đều nhận được mức thông tin phù hợp.",
    href: "#readers",
    Illustration: ReadersIllustration,
  },
]

export function FeatureCards() {
  return (
    <ul className="grid divide-y divide-rule md:grid-cols-3 md:divide-x md:divide-y-0">
      {features.map(({ title, text, href, Illustration }) => (
        <li key={title}>
          <a
            href={href}
            className="group block h-full px-6 py-12 transition-colors hover:bg-cite-wash/60 focus-visible:bg-cite-wash/60 focus-visible:outline-none sm:px-10 sm:py-14"
          >
            <div className="size-14">
              <Illustration />
            </div>
            <h2 className="mt-8 text-xl tracking-tight group-hover:underline group-hover:underline-offset-4">
              {title}
            </h2>
            <p className="mt-3 max-w-[34ch] text-lg leading-relaxed text-graphite">
              {text}
            </p>
          </a>
        </li>
      ))}
    </ul>
  )
}
