import { useQuery } from "@tanstack/react-query"
import { Link, Outlet } from "@tanstack/react-router"
import { PlusIcon, TerminalIcon } from "lucide-react"

import { ApiError, api, keys } from "@/api/client"
import { LiveEvents, useLive } from "@/api/live"
import { UsageStream } from "@/api/usage"
import { cn } from "@/lib/utils"
import { Button } from "@/components/ui/button"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Separator } from "@/components/ui/separator"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"

const links = [
  { to: "/", label: "Workspaces" },
  { to: "/templates", label: "Templates" },
  { to: "/secrets", label: "Secrets" },
] as const

/** Layout is every page's frame; it asks for lo ui when the browser has no session. */
export function Layout() {
  const workspaces = useQuery({
    queryKey: keys.workspaces,
    queryFn: api.workspaces,
  })

  if (workspaces.error instanceof ApiError && workspaces.error.status === 401) {
    return <SignedOut />
  }

  return (
    <LiveEvents>
      <UsageStream>
        <div className="flex min-h-svh flex-col">
          <header className="flex h-14 items-center gap-6 px-6">
            <Link to="/" className="font-heading font-semibold">
              localspace
            </Link>
            <nav className="flex items-center gap-1">
              {links.map((l) => (
                <Button key={l.to} variant="ghost" size="sm" asChild>
                  <Link
                    to={l.to}
                    activeOptions={{ exact: l.to === "/" }}
                    activeProps={{ "aria-current": "page" }}
                  >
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
            </div>
          </header>
          <Separator />
          <main className="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-6 p-6">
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
          <span
            className={cn(
              "size-2 rounded-full",
              connected ? "bg-primary" : "bg-destructive"
            )}
          />
          {connected ? "Live" : "Reconnecting"}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        {connected
          ? "Changes made anywhere, CLI included, show here as they happen"
          : "Waiting for lo ui serve"}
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
          This browser has no session. Run <code>lo ui</code>; it opens this
          page signed in.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}
