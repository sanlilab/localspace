import { useEffect, useState } from "react"
import { toast } from "sonner"

/**
 * useFullscreen puts the element ref is on full screen and takes it back. full follows the browser, which ends full
 * screen on Esc too. container is the element while it is on full screen, for PortalContainer: floating content in the
 * page's body would not show.
 */
export function useFullscreen<T extends HTMLElement>() {
  const [el, ref] = useState<T | null>(null)
  const [full, setFull] = useState(false)

  useEffect(() => {
    const changed = () => {
      setFull(el !== null && document.fullscreenElement === el)
    }
    document.addEventListener("fullscreenchange", changed)

    return () => {
      document.removeEventListener("fullscreenchange", changed)
    }
  }, [el])

  const toggle = () => {
    const step = full ? document.exitFullscreen() : el?.requestFullscreen()
    step?.catch((error: unknown) => {
      toast.error(error instanceof Error ? error.message : "Full screen is not available")
    })
  }

  return { ref, full, toggle, container: full && el !== null ? el : undefined }
}
