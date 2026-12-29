import { useIsMutating } from "@tanstack/react-query"
import { Link, Outlet } from "@tanstack/react-router"
import { PlusIcon, SettingsIcon, TerminalIcon } from "lucide-react"

import { useSharedInstances, useWorkspaces } from "@/api/workspaces"
import { ApiError } from "@/lib/api-client"
import * as c from "@/types/api"
import { LiveEvents, useLive } from "@/lib/live"
import { UsageStream } from "@/lib/usage"
import { cn } from "cn"
import { Button } from "@/components/ui/button"
import { EmptyState } from "@/components/empty-state"
import { Separator } from "@/components/ui/separator"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { Logo } from "@/components/logo"
import { SetupBanner } from "@/components/layouts/setup-banner"
import { UpdateContainer } from "@/components/updates/update.container"
import { moving } from "@/utils/status"

const links = [
  { to: "/", label: "Workspaces" },
  { to: "/flow", label: "Flow" },
  { to: "/templates", label: "Templates" },
  { to: "/secrets", label: "Secrets" },
] as const

/** AppLayout is every page's frame; it asks for lo ui when the browser has no session. */
export function AppLayout() {
  const workspaces = useWorkspaces()
  const shared = useSharedInstances()
  const mutating = useIsMutating()
  // The logo spins while anything moves: an action this page sent, or a unit lo moves from anywhere (the CLI too).
  const busy =
    mutating > 0 ||
    (workspaces.data ?? []).some(
      (w) => w.status === c.StatusStarting || [...w.services, ...w.resources].some((u) => moving(u.status))
    ) ||
    (shared.data ?? []).some((s) => s.status === c.StatusStarting)

  if (workspaces.error instanceof ApiError && workspaces.error.status === 401) {
    return <SignedOut />
  }

  return (
    <LiveEvents>
      <UsageStream>
        <div className="flex min-h-svh flex-col">
          <header className="flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3 md:h-14 md:flex-nowrap md:px-6 md:py-0">
            <Link to="/" className="flex items-center gap-2 font-heading font-semibold">
              <Logo busy={busy} className="size-6" />
              localspace
            </Link>
            <nav className="order-last -mx-2 flex w-[calc(100%+1rem)] items-center gap-1 overflow-x-auto md:order-none md:mx-0 md:w-auto">
              {links.map((l) => (
                <Button key={l.to} variant="ghost" size="sm" asChild>
                  <Link to={l.to} activeOptions={{ exact: l.to === "/" }} activeProps={{ "aria-current": "page" }}>
                    {l.label}
                  </Link>
                </Button>
              ))}
            </nav>
            <div className="ml-auto flex items-center gap-3">
              <UpdateContainer />
              <Connection />
              <Button size="sm" asChild>
                <Link to="/new">
                  <PlusIcon data-icon="inline-start" />
                  <span className="max-sm:sr-only">New workspace</span>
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
          <main className="flex w-full min-w-0 flex-1 flex-col gap-6 p-4 md:p-6">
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
          <span className="max-sm:sr-only">{connected ? "Live" : "Reconnecting"}</span>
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
    <EmptyState icon={TerminalIcon} title="Open the dashboard from the terminal" className="min-h-svh">
      This browser has no session. Run <code>lo ui</code> on the machine that runs localspace; it opens this page signed
      in. For a browser on another machine, run <code>lo ui code</code> on the machine that runs localspace, and open
      the address it prints in that browser.
    </EmptyState>
  )
}
