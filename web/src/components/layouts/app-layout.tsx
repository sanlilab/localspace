import { useIsMutating, useQuery } from "@tanstack/react-query"
import { Link, Outlet } from "@tanstack/react-router"
import { PlusIcon, SettingsIcon, TerminalIcon } from "lucide-react"

import { ApiError, api, keys } from "@/lib/api-client"
import * as c from "@/types/api"
import { LiveEvents, useLive } from "@/lib/live"
import { UsageStream } from "@/lib/usage"
import { cn } from "@/lib/utils"
import { Button } from "@/components/ui/button"
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { Separator } from "@/components/ui/separator"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { Logo } from "@/components/logo"
import { SetupBanner } from "@/components/layouts/setup-banner"

const links = [
  { to: "/", label: "Workspaces" },
  { to: "/flow", label: "Flow" },
  { to: "/templates", label: "Templates" },
  { to: "/secrets", label: "Secrets" },
] as const

/** AppLayout is every page's frame; it asks for lo ui when the browser has no session. */
export function AppLayout() {
  const workspaces = useQuery({
    queryKey: keys.workspaces,
    queryFn: api.workspaces,
  })
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })
  const mutating = useIsMutating()
  // The logo spins while anything moves: an action this page sent, or a unit starting from anywhere (the CLI too).
  const busy =
    mutating > 0 ||
    (workspaces.data ?? []).some(
      (w) => w.status === c.StatusStarting || [...w.services, ...w.resources].some((u) => u.status === c.UnitStarting)
    ) ||
    (shared.data ?? []).some((s) => s.status === c.UnitStarting)

  if (workspaces.error instanceof ApiError && workspaces.error.status === 401) {
    return <SignedOut />
  }

  return (
    <LiveEvents>
      <UsageStream>
        <div className="flex min-h-svh flex-col">
          <header className="flex h-14 items-center gap-6 px-6">
            <Link to="/" className="flex items-center gap-2 font-heading font-semibold">
              <Logo busy={busy} className="size-6" />
              localspace
            </Link>
            <nav className="flex items-center gap-1">
              {links.map((l) => (
                <Button key={l.to} variant="ghost" size="sm" asChild>
                  <Link to={l.to} activeOptions={{ exact: l.to === "/" }} activeProps={{ "aria-current": "page" }}>
                    {l.label}
                  </Link>
                </Button>
              ))}
            </nav>
            <div className="ml-auto flex items-center gap-3">
              <Connection />
              <Button size="sm" asChild>
                <Link to="/new">
                  <PlusIcon data-icon="inline-start" />
                  New workspace
                </Link>
              </Button>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button variant="ghost" size="icon-sm" asChild>
                    <Link to="/settings" aria-label="Settings" activeProps={{ "aria-current": "page" }}>
                      <SettingsIcon />
                    </Link>
                  </Button>
                </TooltipTrigger>
                <TooltipContent>Settings</TooltipContent>
              </Tooltip>
            </div>
          </header>
          <Separator />
          <SetupBanner />
          <main className="flex w-full flex-1 flex-col gap-6 p-6">
            <Outlet />
          </main>
        </div>
      </UsageStream>
    </LiveEvents>
  )
}

function Connection() {
  const { connected } = useLive()

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="flex items-center gap-2 text-xs text-muted-foreground">
          <span className={cn("size-2 rounded-full", connected ? "bg-primary" : "bg-destructive")} />
          {connected ? "Live" : "Reconnecting"}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        {connected ? "Changes made anywhere, CLI included, show here as they happen" : "Waiting for lo ui serve"}
      </TooltipContent>
    </Tooltip>
  )
}

function SignedOut() {
  return (
    <Empty className="min-h-svh">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <TerminalIcon />
        </EmptyMedia>
        <EmptyTitle>Open the dashboard from the terminal</EmptyTitle>
        <EmptyDescription>
          This browser has no session. Run <code>lo ui</code>; it opens this page signed in.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}
