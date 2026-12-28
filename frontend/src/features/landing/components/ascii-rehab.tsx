import { useEffect, useRef } from "react"

import { BACKGROUND } from "./ascii-scene-colors"

/**
 * The hero image: a person practising walking between parallel bars, rendered
 * in three.js and printed as ASCII glyphs. The scene module (and three.js with
 * it) loads once the browser is idle, so it never competes with the first render.
 */
export function AsciiRehab({ className }: { className?: string }) {
  const hostRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const host = hostRef.current
    if (!host) return
    let disposed = false
    let cleanup = () => {}

    const start = () => {
      void import("./ascii-scene").then(({ mountAsciiScene }) => {
        if (!disposed) cleanup = mountAsciiScene(host)
      })
    }
    // Safari has no requestIdleCallback.
    const idle = "requestIdleCallback" in window
    const handle = idle
      ? window.requestIdleCallback(start, { timeout: 2000 })
      : window.setTimeout(start, 200)

    return () => {
      disposed = true
      if (idle) window.cancelIdleCallback(handle)
      else window.clearTimeout(handle)
      cleanup()
    }
  }, [])

  return (
    <div
      ref={hostRef}
      className={className}
      style={{ backgroundColor: BACKGROUND }}
    />
  )
}
