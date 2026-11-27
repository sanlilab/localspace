import { useQueryClient } from "@tanstack/react-query"
import { CheckIcon, CopyIcon, SquareTerminalIcon, TriangleAlertIcon, XIcon } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"

import { keys } from "@/api/client"
import type * as c from "@/api/contract"
import { TerminalSession } from "@/components/shell-view"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { Section } from "@/pages/settings/section"

/** DNSSection says whether names under the domain reach this machine, and how to set the system up once. */
export function DNSSection({ dns }: { dns: c.DNSStatus }) {
  if (!dns.needed) {
    return (
      <Section title="DNS" description="Names reach this machine without a DNS server of localspace's.">
        <p className="text-sm text-muted-foreground">
          .localhost resolves to this machine by itself, and IP and port needs no names. Pick another domain under
          Public URLs to use localspace&apos;s DNS server.
        </p>
      </Section>
    )
  }

  return (
    <Section
      title={`DNS for .${dns.domain}`}
      description={`Names under .${dns.domain} reach this machine only when localspace's DNS server answers them and your system asks it.`}
    >
      <div className="flex flex-col gap-4">
        <ul className="flex flex-col gap-2 text-sm">
          <Check ok={dns.running} label="localspace's DNS server runs" />
          <Check ok={dns.resolver} label={`Your system sends .${dns.domain} to it`} />
        </ul>
        {!dns.running && <p className="text-sm text-muted-foreground">It starts with the proxy, at the next lo up.</p>}
        {!dns.resolver && dns.setup !== "" && (
          <OneTimeSetup
            setup={dns.setup}
            runs={dns.runs}
            path="/api/settings/dns/setup"
            why={`Your system needs to send .${dns.domain} to localspace's DNS server. Writing that takes your password.`}
          />
        )}
      </div>
    </Section>
  )
}

/** HTTPSSection says whether browsers accept the proxy's HTTPS certificates, and how to trust its CA once. */
export function HTTPSSection({ ca }: { ca: c.CAStatus | undefined }) {
  if (ca === undefined) {
    return (
      <Section title="HTTPS" description="Certificates for HTTPS URLs come from the proxy's own local CA.">
        <p className="text-sm text-muted-foreground">
          The proxy makes its CA when it first runs. Turn on HTTPS by default under Public URLs, or use a template with
          https: true, and lo up a workspace.
        </p>
      </Section>
    )
  }

  return (
    <Section
      title="HTTPS"
      description="Certificates for HTTPS URLs come from the proxy's own local CA; browsers accept them once this machine trusts it."
    >
      <div className="flex flex-col gap-4">
        <ul className="flex flex-col gap-2 text-sm">
          <Check ok={ca.trusted} label="This machine trusts localspace's CA" />
        </ul>
        <p className="font-mono text-xs break-all text-muted-foreground">{ca.path}</p>
        {!ca.trusted && ca.setup !== "" && (
          <OneTimeSetup
            setup={ca.setup}
            runs={ca.runs}
            path="/api/settings/ca/trust"
            why="Browsers warn that the connection is not private until your system trusts localspace's CA. Adding it takes your password; restart the browser afterwards. Firefox keeps its own store."
          />
        )}
      </div>
    </Section>
  )
}

interface OneTimeSetupProps {
  /** setup is the lo command that does it; runs is what that runs with sudo. */
  setup: string
  runs: string | undefined
  /** path is the socket that runs setup on a terminal in the page. */
  path: string
  why: string
}

/**
 * OneTimeSetup runs a setup command in a terminal on the page, where sudo asks for the password, or tells how to run it
 * from one's own terminal; the settings refresh when it ends.
 */
function OneTimeSetup({ setup, runs, path, why }: OneTimeSetupProps) {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)

  return (
    <Alert>
      <TriangleAlertIcon />
      <AlertTitle>One-time setup</AlertTitle>
      <AlertDescription className="flex flex-col gap-3">
        <span>
          {why} Set it up here, where sudo asks for it in the terminal below, or run the command in your own terminal.
        </span>
        <Command text={setup} />
        {runs !== undefined && <span className="font-mono text-xs break-all">It runs: {runs}</span>}
        {open ? (
          <TerminalSession
            path={path}
            command={setup}
            className="h-56 w-full"
            onEnd={() => {
              void client.invalidateQueries({ queryKey: keys.settings })
            }}
          />
        ) : (
          <Button
            className="self-start"
            onClick={() => {
              setOpen(true)
            }}
          >
            <SquareTerminalIcon data-icon="inline-start" />
            Set up here
          </Button>
        )}
      </AlertDescription>
    </Alert>
  )
}

function Check({ ok, label }: { ok: boolean; label: string }) {
  return (
    <li className="flex items-center gap-2">
      <span
        className={cn(
          "flex size-5 items-center justify-center rounded-full",
          ok ? "bg-emerald-500/15 text-emerald-600" : "bg-amber-500/15 text-amber-600"
        )}
      >
        {ok ? <CheckIcon className="size-3.5" /> : <XIcon className="size-3.5" />}
      </span>
      {label}
      <span className="sr-only">{ok ? "yes" : "no"}</span>
    </li>
  )
}

/** Command is a shell command to copy. */
function Command({ text }: { text: string }) {
  return (
    <div className="flex items-start gap-2 rounded-md bg-muted px-3 py-2">
      <pre className="min-w-0 flex-1 overflow-x-auto font-mono text-xs whitespace-pre-wrap">{text}</pre>
      <Button
        type="button"
        variant="ghost"
        size="icon-xs"
        aria-label="Copy the command"
        onClick={() => {
          void navigator.clipboard.writeText(text).then(() => toast.success("Copied"))
        }}
      >
        <CopyIcon />
      </Button>
    </div>
  )
}
