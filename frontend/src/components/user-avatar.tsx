import { useId } from "react"

import { strideSymbolPath } from "@/components/layout/wordmark"
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { cn } from "@/lib/utils"

// Brand gradients: cobalt, a deeper teal than --spark, and navy...
const GRADIENTS = [
  ["#1e4bff", "#0f8a82"],
  ["#0a1f44", "#1e4bff"],
  ["#0f8a82", "#0a1f44"],
  ["#2f5bff", "#0a1f44"],
  ["#0a1f44", "#0f8a82"],
] as const

const ANGLES = [0, 45, 90, 135] as const

/**
 * A user's photo when they have one (`src` is a same-origin API URL), else
 * their Prelude avatar. Decorative: the user's name always sits beside it.
 */
export function UserAvatar({
  id,
  src,
  className,
}: {
  id: number
  src?: string | null
  className?: string
}) {
  return (
    <Avatar className={cn("size-7 after:border-transparent", className)}>
      {src ? <AvatarImage src={src} alt="" /> : null}
      <AvatarFallback className="relative overflow-hidden bg-transparent">
        <DefaultAvatarArt seed={id} />
      </AvatarFallback>
    </Avatar>
  )
}

/**
 * The default avatar: a brand gradient behind the Stride symbol's two leaning
 * bars, both picked from the user's id so everyone keeps the same one.
 */
function DefaultAvatarArt({ seed }: { seed: number }) {
  const gradientId = useId()
  const hash = mix(seed)
  const [from, to] = GRADIENTS[hash % GRADIENTS.length]
  const angle = ANGLES[(hash >>> 4) % ANGLES.length]
  const shift = ((hash >>> 8) % 5) * 12 - 24

  return (
    <svg
      viewBox="0 0 256 256"
      className="absolute inset-0"
      // Inline, because menu buttons size every svg inside them with [&_svg]:size-4...
      style={{ width: "100%", height: "100%" }}
      aria-hidden
      focusable="false"
    >
      <defs>
        <linearGradient
          id={gradientId}
          gradientTransform={`rotate(${angle} 0.5 0.5)`}
        >
          <stop offset="0" stopColor={from} />
          <stop offset="1" stopColor={to} />
        </linearGradient>
      </defs>
      <rect width="256" height="256" fill={`url(#${gradientId})`} />
      <path
        d={strideSymbolPath}
        fill="#fff"
        opacity="0.22"
        transform={`translate(${shift - 40} ${20 - shift / 2}) scale(1.35)`}
      />
    </svg>
  )
}

/** Spreads neighbouring ids apart, so users 1, 2 and 3 don't look alike... */
function mix(value: number) {
  let hash = Math.imul(value ^ 0x9e3779b9, 0x85ebca6b)
  hash ^= hash >>> 13
  hash = Math.imul(hash, 0xc2b2ae35)
  return (hash ^ (hash >>> 16)) >>> 0
}
