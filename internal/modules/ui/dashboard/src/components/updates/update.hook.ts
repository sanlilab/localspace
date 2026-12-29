import { useEffect, useRef } from "react"
import { toast } from "sonner"

import { useStartUpdate, useUpdateState } from "@/api/update"
import { keepUpdated, takeUpdated } from "@/components/updates/updated.store"

/**
 * useUpdate is the newer releases, how far an update is, and what starts one. When the new localspace answers in
 * place of the one that this page updated, the page loads again to become the new one too, and says so.
 */
export function useUpdate() {
  const { update, lost } = useUpdateState()
  const start = useStartUpdate()
  const from = useRef<string | null>(null)
  const current = update?.current
  const running = update?.progress !== undefined

  useEffect(() => {
    const version = takeUpdated()
    if (version !== null) {
      toast.success(`localspace is now ${version}`)
    }
  }, [])

  useEffect(() => {
    if (current === undefined) {
      return
    }

    if (running) {
      from.current = current
    } else if (from.current !== null && from.current !== current) {
      keepUpdated(current)
      location.reload()
    }
  }, [current, running])

  return { update, lost, start }
}
