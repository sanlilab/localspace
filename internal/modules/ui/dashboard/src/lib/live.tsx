import { useQueryClient, type QueryClient } from "@tanstack/react-query"
import { createContext, use, useEffect, useState, type ReactNode } from "react"
import { toast } from "sonner"

import { sharedName } from "@/api/workspaces"
import { api, keys } from "@/lib/api-client"
import * as c from "@/types/api"
import { decode } from "@/lib/decode"
import { preloadSeq } from "@/lib/preload"
import { openStream } from "@/lib/stream.client"

/** How long before the page opened an event is still news worth a toast; older ones are the stream's backlog. */
const newsWindowMs = 5_000
/** How many events the page keeps for the activity views. */
const kept = 500

interface Live {
  /** events are the events seen since the page opened, after the stream's backlog, oldest first. */
  events: c.Event[]
  connected: boolean
}

const LiveContext = createContext<Live>({ events: [], connected: false })

/**
 * LiveEvents follows /api/events while the page is open: every event refreshes the workspace and shared instance
 * queries, and failures raise a toast. The browser reconnects by itself, resuming after the last event it got
 * (Last-Event-ID), so nothing is missed while lo ui serve restarts.
 */
export function LiveEvents({ children }: { children: ReactNode }) {
  const client = useQueryClient()
  const [live, setLive] = useState<Live>({ events: [], connected: false })

  useEffect(() => {
    const opened = Date.now()
    const source = openStream("/api/events")

    source.addEventListener("open", () => {
      setLive((l) => ({ ...l, connected: true }))
    })
    source.addEventListener("error", () => {
      setLive((l) => ({ ...l, connected: false }))
    })
    source.addEventListener("message", (message: MessageEvent<string>) => {
      const event = decode<c.Event>(message.data)

      setLive((l) => ({ ...l, events: [...l.events.slice(1 - kept), event] }))
      // The page's first data already holds the backlog's events up to its seq.
      if (event.seq > preloadSeq()) {
        void client.invalidateQueries({ queryKey: keys.workspaces })
        void client.invalidateQueries({ queryKey: keys.shared })
        void client.invalidateQueries({ queryKey: keys.graph })
      }

      if (Date.parse(event.at) >= opened - newsWindowMs) {
        void notify(client, event)
      }
    })

    return () => {
      source.close()
    }
  }, [client])

  return <LiveContext value={live}>{children}</LiveContext>
}

/** useLive is the stream's state: its events and whether it is connected. */
export function useLive(): Live {
  return use(LiveContext)
}

/** notify toasts a failure, naming its workspace or shared instance; the lists load first on a fresh page. */
async function notify(client: QueryClient, event: c.Event) {
  // Cached lists are fine: the owner existed before the event that names it.
  const [workspaces, shared] = await Promise.all([
    client.query({
      queryKey: keys.workspaces,
      queryFn: api.workspaces,
      staleTime: "static",
    }),
    client.query({
      queryKey: keys.shared,
      queryFn: api.shared,
      staleTime: "static",
    }),
  ]).catch(() => [[], []] as const)
  const instance = shared.find((s) => s.id === event.owner)
  const owner = workspaces.find((w) => w.id === event.owner)?.name ?? (instance ? sharedName(instance) : event.owner)
  const what = event.unit ? `${owner}/${event.unit}` : owner

  switch (event.type) {
    case c.EventUnitFailed:
      toast.error(`${what} failed`, { description: event.message })
      break
    case c.EventUnitExited:
      toast.warning(`${what} stopped on its own`, {
        description: event.message,
      })
      break
    case c.EventUnitRestarted:
      toast.info(`${what} started again`, { description: event.message })
      break
    case c.EventUnitHealth:
      toast.warning(`${what} health changed`, { description: event.message })
      break
    case c.EventWorkspaceBroken:
      toast.error(`${what} is broken`, { description: event.message })
      break
  }
}
