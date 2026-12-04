import { Link } from "@tanstack/react-router"
import { SquareTerminalIcon, TriangleAlertIcon } from "lucide-react"
import { useState } from "react"

import { useRefreshSettings, useSettings } from "@/api/settings"
import type * as c from "@/types/api"
import { TerminalSession } from "@/components/terminal/shell-view"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"

/** pending names what this machine's one-time setup still has to do; empty when nothing. */
function pending(s: c.Settings) {
  const left: string[] = []
  if (s.dns.needed && !s.dns.resolver) {
    const missing = s.dns.domains.filter((d) => !d.resolver).map((d) => (d.default === true ? `.${d.name}` : d.name))
    left.push(`names in ${missing.length > 0 ? missing.join(", ") : `.${s.dns.domain}`}`)
  }

  if (s.ca !== undefined && s.ca.needed && !s.ca.trusted) {
    left.push("HTTPS certificates")
  }

  return left
}

/**
 * SetupBanner sits under the header while this machine's one-time setup is not done, and runs `lo setup` in a terminal
 * on the page, where sudo asks for the password once.
 */
export function SetupBanner() {
  const settings = useSettings()
  const refreshSettings = useRefreshSettings()
  const [open, setOpen] = useState(false)
  const left = settings.data ? pending(settings.data) : []

  if (left.length === 0 && !open) {
    return null
  }

  return (
    <div className="flex items-center gap-3 border-b bg-amber-50 px-6 py-2 text-sm text-amber-900 dark:bg-amber-500/10 dark:text-amber-200">
      <TriangleAlertIcon className="size-4 shrink-0" />
      <span className="flex-1">
        This machine needs a one-time setup so {left.join(" and ")} work in the browser.{" "}
        <Link to="/settings/$section" params={{ section: "dns" }} className="underline underline-offset-2">
          Details
        </Link>
      </span>
      <Dialog open={open} onOpenChange={setOpen}>
        <Button
          size="sm"
          onClick={() => {
            setOpen(true)
          }}
        >
          <SquareTerminalIcon data-icon="inline-start" />
          Set up
        </Button>
        <DialogContent className="sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>Set this machine up</DialogTitle>
            <DialogDescription>
              lo setup does it all with one password: sudo asks for it in the terminal below. The same works from your
              own terminal.
            </DialogDescription>
          </DialogHeader>
          {open && (
            <TerminalSession
              path="/api/settings/setup"
              command="lo setup"
              className="h-64 w-full"
              onEnd={refreshSettings}
            />
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
