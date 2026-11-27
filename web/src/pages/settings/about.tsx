import { useMutation, useQuery } from "@tanstack/react-query"
import { ArrowUpRightIcon, CheckIcon, RefreshCwIcon } from "lucide-react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Spinner } from "@/components/ui/spinner"
import { formatSince } from "@/lib/time"

/** AboutSection is `lo about`: the version and where localspace keeps things, and a check for a newer release. */
export function AboutSection() {
  const about = useQuery({ queryKey: keys.about, queryFn: () => api.about(false) })
  const check = useMutation({ mutationFn: () => api.about(true) })
  const a = check.data ?? about.data

  return (
    <Card>
      <CardHeader>
        <CardTitle>About</CardTitle>
        <CardDescription>This localspace, the same as lo about.</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        {a && (
          <dl className="grid grid-cols-[8rem_1fr] gap-x-4 gap-y-2 text-sm">
            <dt className="text-muted-foreground">Version</dt>
            <dd className="font-mono">{a.version}</dd>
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
          {check.data && <UpdateResult about={check.data} />}
          {check.error && <p className="text-sm text-destructive">{check.error.message}</p>}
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
