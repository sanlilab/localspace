import { cn } from "cn"
import { useState } from "react"

const o = { cx: 38.25, cy: 38.5, r: 9.75 }

/**
 * Logo is the localspace icon (assets/icon.svg), and the dashboard's activity light. When it mounts its "l" blinks like
 * a terminal cursor and then its "o" pops in. While busy an arc runs around the "o"; when that ends the "o" beats once
 * and a ring leaves it, then it rests.
 */
export function Logo({ busy, className }: { busy: boolean; className?: string }) {
  const [wasBusy, setWasBusy] = useState(busy)
  const [settling, setSettling] = useState(false)
  // The pop belongs to the first appearance only; once the "o" has been busy it must not vanish and pop again.
  const [fresh, setFresh] = useState(true)
  if (busy !== wasBusy) {
    setWasBusy(busy)
    setFresh(false)
    setSettling(!busy && !window.matchMedia("(prefers-reduced-motion: reduce)").matches)
  }

  let motion = ""
  if (busy) {
    motion = "animate-spin"
  } else if (settling) {
    motion = "animate-logo-beat"
  } else if (fresh) {
    motion = "motion-safe:animate-logo-pop"
  }

  return (
    <svg viewBox="0 0 64 64" aria-hidden="true" className={className}>
      <rect width="64" height="64" rx="16" fill="#0F0F12" />
      <rect x=".5" y=".5" width="63" height="63" rx="15.5" fill="none" stroke="#fff" strokeOpacity=".12" />
      <rect x="12.25" y="12" width="8" height="40" rx="4" fill="#fff" className="motion-safe:animate-cursor-blink" />
      {busy && <circle {...o} fill="none" stroke="#fff" strokeWidth="7.5" opacity=".25" />}
      {settling && (
        <circle
          {...o}
          fill="none"
          stroke="#fff"
          strokeWidth="7.5"
          className="origin-center animate-logo-ripple transform-fill"
          onAnimationEnd={() => {
            setSettling(false)
          }}
        />
      )}
      <circle
        {...o}
        fill="none"
        stroke="#fff"
        strokeWidth="7.5"
        strokeDasharray={busy ? "18 43.26" : undefined}
        className={cn("origin-center transform-fill", motion)}
      />
    </svg>
  )
}
