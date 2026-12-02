// Line icons for the condition covers. They draw in currentColor so they
// follow each cover's text colour.

function Icon({ children }: { children: React.ReactNode }) {
  return (
    <svg
      viewBox="0 0 48 48"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="size-16 sm:size-20"
      aria-hidden
    >
      {children}
    </svg>
  )
}

/** Brain, for stroke. */
function Brain() {
  return (
    <Icon>
      <path d="M24 11c-2.5-3.5-8.5-3.5-10.5.5-4 0-6.5 3.5-5.5 7-3 2-3 7 0 9-1 4 1.5 8 5.5 8 2 3.5 7.5 4 10.5.5 3 3.5 8.5 3 10.5-.5 4 0 6.5-4 5.5-8 3-2 3-7 0-9 1-3.5-1.5-7-5.5-7-2-4-8-4-10.5-.5z" />
      <path d="M24 11v24.5M16 19c2 0 4 1.5 4 4M32 19c-2 0-4 1.5-4 4M15 29c2.5 0 4-1 5-3M33 29c-2.5 0-4-1-5-3" />
    </Icon>
  )
}

/** Femur and tibia meeting at an implant, for knee replacement. */
function Knee() {
  return (
    <Icon>
      <path d="M20 3v12c-3 1-5 4-4 7h16c1-3-1-6-4-7V3" />
      <path d="M15 25.5h18" strokeWidth="3" />
      <path d="M16 29h16c0 3-2 4-3 5v11M19 34v11M16 29c0 3 2 4 3 5" />
    </Icon>
  )
}

/** Pelvis and femur with a break across the neck, for hip fracture. */
function Hip() {
  return (
    <Icon>
      <path d="M5 6c1 9 6 15 14 16M43 6c-1 9-6 15-14 16M19 22c1 4 9 4 10 0" />
      <circle cx="35" cy="25" r="4" />
      <path d="M32 28l-6 6v11M35.5 29l-5 6v10" />
      <path d="M27 29.5l2.5 1-1.5 1.5 2.5 1" />
    </Icon>
  )
}

/** Lumbar vertebrae with an ache mark, for low back pain. */
function Spine() {
  return (
    <Icon>
      <rect x="17" y="4" width="14" height="6" rx="2" />
      <rect x="17" y="13" width="14" height="6" rx="2" />
      <rect x="17" y="22" width="14" height="6" rx="2" />
      <rect x="17" y="31" width="14" height="6" rx="2" />
      <path d="M24 40v4M37 23l5-2M37 28h6M37 33l5 2" />
    </Icon>
  )
}

/** Wheelchair, for spinal cord injury. */
function Wheelchair() {
  return (
    <Icon>
      <circle cx="20" cy="9" r="3.5" />
      <path d="M20 14v12h10l5 11h4" />
      <path d="M20 19h9" />
      <path d="M14 22a10 10 0 1 0 14 12" />
    </Icon>
  )
}

/** Hand with tremor marks, for Parkinson's disease. */
function Tremor() {
  return (
    <Icon>
      <path d="M19 38V19a2.5 2.5 0 0 1 5 0v9M24 27V12a2.5 2.5 0 0 1 5 0v15M29 26V15a2.5 2.5 0 0 1 5 0v14c0 8-5 14-12 14h-1c-4 0-7-2-9-6l-4-8a2.5 2.5 0 0 1 4.5-2.5L19 32" />
      <path d="M8 12c-2 2.5-2 6.5 0 9M41 10c2 2.5 2 6.5 0 9" />
    </Icon>
  )
}

export const conditionIcons = {
  Stroke: Brain,
  "Knee replacement": Knee,
  "Hip fracture": Hip,
  "Low back pain": Spine,
  "Spinal cord injury": Wheelchair,
  "Parkinson's disease": Tremor,
} as const
