import { useSyncExternalStore } from "react"

/** narrowQuery is Tailwind's sm breakpoint turned around: a window narrower than 640px, a phone's. */
const narrowQuery = "(max-width: 639px)"

function subscribe(changed: () => void) {
  const query = window.matchMedia(narrowQuery)
  query.addEventListener("change", changed)

  return () => {
    query.removeEventListener("change", changed)
  }
}

/** useNarrow says whether the window is as narrow as a phone's, for a layout that CSS alone cannot switch. */
export function useNarrow() {
  return useSyncExternalStore(subscribe, () => window.matchMedia(narrowQuery).matches)
}
