import { ArrowUpRightIcon, BugIcon, CheckIcon, RefreshCwIcon, TagIcon } from "lucide-react"
import { siGithub } from "simple-icons"

import { useAbout, useCheckUpdate } from "@/features/settings/api/settings"
import type * as c from "@/types/api"
import { Button } from "@/components/ui/button"
import { Logo } from "@/components/logo"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Spinner } from "@/components/ui/spinner"
import { formatSince } from "@/utils/time"

/** repo is localspace's home on GitHub: its code, releases and issues. */
const repo = "https://github.com/sanlilab/localspace"

/** AboutSection is `lo about`: the version and where localspace keeps things, and a check for a newer release. */
export function AboutSection() {
  const about = useAbout()
  const check = useCheckUpdate()
  const a = check.data ?? about.data
  // A command found a newer release in the last 24 hours: show it before the user asks.
  const found = check.data ?? (about.data?.update === true ? about.data : undefined)

  return (
    <Card>
      <CardHeader>
        <CardTitle className="sr-only">About</CardTitle>
        <div className="flex items-center gap-4">
          {/* The logo is the activity light: its arc runs while the update check asks. */}
          <Logo busy={check.isPending} className="size-14" />
          <div className="flex flex-col gap-0.5">
            <span className="font-heading text-xl font-semibold">localspace</span>
            <span className="font-mono text-sm text-muted-foreground">{a?.version ?? "…"}</span>
          </div>
        </div>
        <CardDescription className="pt-2 text-base">
          Every branch of your whole system, running side by side on your machine.
        </CardDescription>
        <div className="flex flex-wrap gap-2 pt-2">
          <Button variant="outline" size="sm" asChild>
            <a href={repo} target="_blank" rel="noreferrer">
              <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" data-icon="inline-start">
                <path d={siGithub.path} />
              </svg>
              sanlilab/localspace
            </a>
          </Button>
          <Button variant="outline" size="sm" asChild>
            <a href={`${repo}/releases`} target="_blank" rel="noreferrer">
              <TagIcon data-icon="inline-start" />
              Releases
            </a>
          </Button>
          <Button variant="outline" size="sm" asChild>
            <a href={`${repo}/issues/new`} target="_blank" rel="noreferrer">
              <BugIcon data-icon="inline-start" />
              Report an issue
            </a>
          </Button>
        </div>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        {a && (
          <dl className="grid grid-cols-[8rem_1fr] gap-x-4 gap-y-2 text-sm">
            {a.commit !== undefined && (
              <>
                <dt className="text-muted-foreground">Commit</dt>
                <dd className="truncate font-mono" title={a.commit}>
                  {a.commit}
                </dd>
              </>
            )}
            <dt className="text-muted-foreground">Built with</dt>
            <dd className="font-mono">
              {a.go} {a.os}/{a.arch}
            </dd>
            <dt className="text-muted-foreground">State</dt>
            <dd className="truncate font-mono" title={a.home}>
              {a.home}
            </dd>
            <dt className="text-muted-foreground">Settings</dt>
            <dd className="truncate font-mono" title={a.config}>
              {a.config}
            </dd>
          </dl>
        )}
        <div className="flex flex-col gap-3 rounded-lg border p-4">
          <div className="flex items-center gap-3">
            <div className="flex-1 text-sm font-medium">Updates</div>
            <Button
              variant="outline"
              size="sm"
              disabled={check.isPending}
              onClick={() => {
                check.mutate()
              }}
            >
              {check.isPending ? <Spinner data-icon="inline-start" /> : <RefreshCwIcon data-icon="inline-start" />}
              Check for updates
            </Button>
          </div>
          {found && <UpdateResult about={found} />}
          {check.error && <p className="text-sm text-destructive">{check.error.message}</p>}
          <p className="text-xs text-muted-foreground">
            In a terminal, <code>lo self-update --check</code> shows the same, and <code>lo self-update</code> installs
            the new release.
          </p>
        </div>
      </CardContent>
    </Card>
  )
}

function UpdateResult({ about: a }: { about: c.About }) {
  if (a.update && a.latest) {
    return (
      <div className="flex items-center gap-3 text-sm">
        <span>
          <span className="font-medium">{a.latest.version}</span> is out, published {formatSince(a.latest.published)}.
        </span>
        <Button size="sm" asChild>
          <a href={a.latest.url} target="_blank" rel="noreferrer">
            See the release
            <ArrowUpRightIcon data-icon="inline-end" />
          </a>
        </Button>
        <span className="text-muted-foreground">
          Run <code>lo self-update</code>.
        </span>
      </div>
    )
  }

  if (a.check !== undefined) {
    return <p className="text-sm text-muted-foreground">{a.check}</p>
  }

  return (
    <p className="flex items-center gap-2 text-sm text-emerald-600 dark:text-emerald-400">
      <CheckIcon className="size-4" />
      Up to date{a.latest ? `: ${a.latest.version} is the latest release` : ""}.
    </p>
  )
}
