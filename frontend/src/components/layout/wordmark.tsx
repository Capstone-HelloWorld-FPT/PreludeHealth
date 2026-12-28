// The Prelude logo: the Stride symbol (two blocks leaning 15°, the second a
// step higher: one stride, and the two rails of the parallel bars) beside a
// custom geometric wordmark. Both draw in currentColor.

export const strideSymbolPath =
  "M42.5 224H98.5L141.4 64H85.4ZM114.5 184H170.5L213.4 24H157.4Z"

const wordmarkPath =
  "M3 40V3H17A10.5 10.5 0 0 1 17 24H3M46 40V3H60A10.5 10.5 0 0 1 60 24H46M58 24L72 40M113 3H90V37H113M90 20H109M128 0V37H151M166 0V25A12 12 0 0 0 190 25V0M208 3V37H219A17 17 0 0 0 219 3ZM277 3H254V37H277M254 20H273"

export function StrideSymbol({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 256 256" className={className} aria-hidden>
      <path d={strideSymbolPath} fill="currentColor" />
    </svg>
  )
}

export function PreludeWordmark({ className }: { className?: string }) {
  return (
    <svg viewBox="-3 -3 283 46" className={className} aria-hidden>
      <path
        d={wordmarkPath}
        fill="none"
        stroke="currentColor"
        strokeWidth="6"
        strokeLinecap="butt"
        strokeLinejoin="miter"
      />
    </svg>
  )
}

/** The logo lockup, linking back to the top of the page. */
export function Wordmark({ onClick }: { onClick?: () => void }) {
  return (
    <a
      href="#top"
      onClick={onClick}
      aria-label="Prelude, về đầu trang"
      className="flex shrink-0 items-center gap-2.5 rounded-sm text-ink focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <StrideSymbol className="size-7" />
      <PreludeWordmark className="h-[13px] w-auto" />
    </a>
  )
}
