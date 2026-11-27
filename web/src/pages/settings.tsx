import { useQuery } from "@tanstack/react-query"
import { CheckIcon, CopyIcon, RotateCwIcon, TriangleAlertIcon, XIcon } from "lucide-react"
import { Skeleton } from "skullet/react"
import { toast } from "sonner"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { sampleSettings } from "@/api/samples"
import { TextSizeField, ThemeField } from "@/components/display-settings"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { FieldGroup } from "@/components/ui/field"
import { cn } from "@/lib/utils"
import { ProxyForm } from "@/pages/settings/proxy-form"

/** SettingsPage holds what this browser keeps (theme, text size) and what this machine keeps (public URLs). */
export function SettingsPage() {
  const settings = useQuery({ queryKey: keys.settings, queryFn: api.settings })

  return (
    <>
      <div className="flex flex-col gap-1">
        <h1 className="font-heading text-2xl font-semibold">Settings</h1>
        <p className="text-sm text-muted-foreground">
          Public URLs are this machine&apos;s, in config.yaml, the same for the CLI; the look is this browser&apos;s.
        </p>
      </div>
      <div className="grid items-start gap-6 lg:grid-cols-[3fr_2fr]">
        <Card>
          <CardHeader>
            <CardTitle>Public URLs</CardTitle>
            <CardDescription>
              How browsers reach a workspace&apos;s services. A change applies to the proxy at once; running services
              get the new URLs in their env when they restart.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Skeleton data={settings.data} sample={sampleSettings} label="Loading the settings">
              {(s) => <ProxyForm settings={s} />}
            </Skeleton>
          </CardContent>
        </Card>
        <div className="flex flex-col gap-6">
          {settings.data && <Restart workspaces={settings.data.restart ?? []} />}
          {settings.data?.dns.needed === true && <DNSCard dns={settings.data.dns} />}
          <Card>
            <CardHeader>
              <CardTitle>Appearance</CardTitle>
              <CardDescription>Kept in this browser.</CardDescription>
            </CardHeader>
            <CardContent>
              <FieldGroup>
                <ThemeField />
                <TextSizeField />
              </FieldGroup>
            </CardContent>
          </Card>
        </div>
      </div>
    </>
  )
}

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

/** DNSCard says whether names under the domain reach this machine, and how to set the system up once. */
function DNSCard({ dns }: { dns: c.DNSStatus }) {
  const ready = dns.running && dns.resolver

  return (
    <Card>
      <CardHeader>
        <CardTitle>DNS for .{dns.domain}</CardTitle>
        <CardDescription>
          Names under .{dns.domain} reach this machine only when localspace&apos;s DNS server answers them and your
          system asks it.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <ul className="flex flex-col gap-2 text-sm">
          <Check ok={dns.running} label="localspace's DNS server runs" />
          <Check ok={dns.resolver} label={`Your system sends .${dns.domain} to it`} />
        </ul>
        {!ready && dns.setup !== "" && (
          <Alert>
            <TriangleAlertIcon />
            <AlertTitle>One-time setup</AlertTitle>
            <AlertDescription className="flex flex-col gap-2">
              <span>Run this once in a terminal; it asks for your password. localspace never runs sudo itself.</span>
              <Command text={dns.setup} />
            </AlertDescription>
          </Alert>
        )}
      </CardContent>
    </Card>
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
