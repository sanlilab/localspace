import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useParams } from "@tanstack/react-router"
import {
  CheckIcon,
  CopyIcon,
  GlobeIcon,
  InfoIcon,
  NetworkIcon,
  PaletteIcon,
  RotateCwIcon,
  SquareTerminalIcon,
  TriangleAlertIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import { useState, type ReactNode } from "react"
import { Skeleton } from "skullet/react"
import { toast } from "sonner"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { sampleSettings } from "@/api/samples"
import { TextSizeField, ThemeField } from "@/components/display-settings"
import { TerminalSession } from "@/components/shell-view"
import { TerminalFields } from "@/components/terminal-settings"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { FieldGroup } from "@/components/ui/field"
import { cn } from "@/lib/utils"
import { AboutSection } from "@/pages/settings/about"
import { ProxyForm } from "@/pages/settings/proxy-form"

/** The settings page's sections, in its menu's order; each is a path, /settings/<section>. */
export const sections = ["public-urls", "dns", "appearance", "terminal", "about"] as const

export type SectionName = (typeof sections)[number]

const isSection = (s: string): s is SectionName => (sections as readonly string[]).includes(s)

const menu: Record<SectionName, { label: string; icon: LucideIcon; scope: string }> = {
  "public-urls": { label: "Public URLs", icon: GlobeIcon, scope: "This machine" },
  dns: { label: "DNS", icon: NetworkIcon, scope: "This machine" },
  appearance: { label: "Appearance", icon: PaletteIcon, scope: "This browser" },
  terminal: { label: "Terminal", icon: SquareTerminalIcon, scope: "This browser" },
  about: { label: "About", icon: InfoIcon, scope: "localspace" },
}

/**
 * SettingsPage is a menu of sections on the left and the chosen one on the right: what this machine keeps in
 * config.yaml (public URLs, DNS), the same for the CLI, what this browser keeps (appearance, terminals), and what this
 * localspace is (about).
 */
export function SettingsPage() {
  const param = useParams({ from: "/settings/$section" }).section
  const section: SectionName = isSection(param) ? param : "public-urls"
  const settings = useQuery({ queryKey: keys.settings, queryFn: api.settings })

  return (
    <div className="grid gap-8 md:grid-cols-[13rem_1fr]">
      <nav aria-label="Settings" className="flex flex-col gap-4">
        <h1 className="px-2 font-heading text-2xl font-semibold">Settings</h1>
        {["This machine", "This browser", "localspace"].map((scope) => (
          <div key={scope} className="flex flex-col gap-1">
            <span className="px-2 text-xs font-medium text-muted-foreground">{scope}</span>
            {sections
              .filter((s) => menu[s].scope === scope)
              .map((s) => {
                const Icon = menu[s].icon

                return (
                  <Link
                    key={s}
                    to="/settings/$section"
                    params={{ section: s }}
                    aria-current={s === section ? "page" : undefined}
                    className={cn(
                      "flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-muted",
                      s === section && "bg-muted font-medium"
                    )}
                  >
                    <Icon className="size-4 text-muted-foreground" />
                    {menu[s].label}
                    {s === "dns" && settings.data?.dns.needed === true && !dnsReady(settings.data.dns) && (
                      <span className="ml-auto size-2 rounded-full bg-amber-500" aria-label="needs setup" />
                    )}
                  </Link>
                )
              })}
          </div>
        ))}
      </nav>
      <div className="flex max-w-3xl min-w-0 flex-col gap-6">
        {section === "public-urls" && (
          <>
            {settings.data && <Restart workspaces={settings.data.restart ?? []} />}
            <Section
              title="Public URLs"
              description="How browsers reach a workspace's services. A change applies to the proxy at once; running services get the new URLs in their env when they restart."
            >
              <Skeleton data={settings.data} sample={sampleSettings} label="Loading the settings">
                {(s) => <ProxyForm settings={s} />}
              </Skeleton>
            </Section>
          </>
        )}
        {section === "dns" && (
          <Skeleton data={settings.data} sample={sampleSettings} label="Loading the DNS status">
            {(s) => <DNSSection dns={s.dns} />}
          </Skeleton>
        )}
        {section === "appearance" && (
          <Section title="Appearance" description="How the dashboard looks, kept in this browser.">
            <FieldGroup>
              <ThemeField />
              <TextSizeField />
            </FieldGroup>
          </Section>
        )}
        {section === "terminal" && (
          <Section
            title="Terminal"
            description="How every log and shell of the dashboard looks, kept in this browser; a terminal's own settings button changes the same."
          >
            <TerminalFields />
          </Section>
        )}
        {section === "about" && <AboutSection />}
      </div>
    </div>
  )
}

function Section({ title, description, children }: { title: string; description: string; children: ReactNode }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}

const dnsReady = (dns: c.DNSStatus) => dns.running && dns.resolver

/** Restart names the workspaces whose running services still have the old public URLs in their env. */
function Restart({ workspaces }: { workspaces: string[] }) {
  if (workspaces.length === 0) {
    return null
  }

  return (
    <Alert>
      <RotateCwIcon />
      <AlertTitle>Restart to use the new URLs</AlertTitle>
      <AlertDescription>
        {workspaces.join(", ")} {workspaces.length === 1 ? "runs" : "run"} with the old public URLs in the env; the
        proxy already answers at the new ones.
      </AlertDescription>
    </Alert>
  )
}

/** DNSSection says whether names under the domain reach this machine, and how to set the system up once. */
function DNSSection({ dns }: { dns: c.DNSStatus }) {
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
        {!dns.resolver && dns.setup !== "" && <ResolverSetup dns={dns} />}
      </div>
    </Section>
  )
}

/**
 * ResolverSetup runs `lo proxy dns setup` in a terminal on the page, where sudo asks for the password, or tells how to
 * run it from one's own terminal; the status refreshes when it ends.
 */
function ResolverSetup({ dns }: { dns: c.DNSStatus }) {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)

  return (
    <Alert>
      <TriangleAlertIcon />
      <AlertTitle>One-time setup</AlertTitle>
      <AlertDescription className="flex flex-col gap-3">
        <span>
          Your system needs to send .{dns.domain} to localspace&apos;s DNS server. Writing that takes your password: set
          it up here, where sudo asks for it in the terminal below, or run the command in your own terminal.
        </span>
        <Command text={dns.setup} />
        {dns.runs !== undefined && <span className="font-mono text-xs break-all">It runs: {dns.runs}</span>}
        {open ? null : (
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
        {open && (
          <TerminalSession
            path="/api/settings/dns/setup"
            command={dns.setup}
            className="h-56 w-full"
            onEnd={() => {
              void client.invalidateQueries({ queryKey: keys.settings })
            }}
          />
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
