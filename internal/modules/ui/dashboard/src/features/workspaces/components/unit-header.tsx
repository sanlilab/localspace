import { RotateCcwIcon } from "lucide-react"

import type * as c from "@/types/api"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { RemoteHost, commitURL } from "@/components/repo-source"
import { ImageSource } from "@/components/image-source"
import { HealthBadge } from "@/components/health-badge"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { RestartMark } from "@/features/workspaces/components/restart-mark"
import { ResetResource } from "@/features/workspaces/components/reset-resource"
import { ServiceActions } from "@/features/workspaces/components/service-actions"
import { WhereButton } from "@/features/workspaces/components/where-button"
import { formatSince } from "@/utils/time"
import type { Unit } from "@/features/workspaces/components/unit-tabs"

export function UnitHeader({
  workspace: w,
  unit,
  source,
}: {
  workspace: c.Workspace
  unit: Unit
  source: c.Source | undefined
}) {
  const s = unit.state
  const port = s.hostPort === undefined ? "" : ` · 127.0.0.1:${String(s.hostPort)}`
  const how =
    unit.kind === "service"
      ? `${frameworkLabel(unit.state.framework, unit.state.run)} · ${unit.state.run}${port}`
      : `${unit.state.kind} · ${unit.state.isolation}${port}`

  return (
    <div className="flex flex-wrap items-start gap-4">
      <div className="grid size-12 place-items-center rounded-xl bg-muted">
        {unit.kind === "service" ? (
          <ServiceLogo framework={unit.state.framework} run={unit.state.run} className="size-7" />
        ) : (
          <FrameworkLogo framework={unit.state.kind} className="size-7" />
        )}
      </div>
      <div className="flex min-w-0 flex-col gap-1">
        <div className="flex items-center gap-3">
          <h1 className="font-heading text-2xl font-semibold">{s.name}</h1>
          <StatusBadge status={s.status} />
          {unit.kind === "service" && (
            <HealthBadge health={unit.state.health} reason={unit.state.healthReason} restarts={unit.state.restarts} />
          )}
          {s.startedAt && <span className="text-sm text-muted-foreground">{formatSince(s.startedAt)}</span>}
          {unit.kind === "service" && <RestartMark workspace={w.name} service={unit.state} />}
        </div>
        <p className="text-sm text-muted-foreground">
          {how}
          {unit.kind === "service" && unit.state.command && (
            <span className="font-mono text-xs"> · {unit.state.command}</span>
          )}
        </p>
        {unit.kind === "service" && unit.state.image && <ImageSource image={unit.state.image} inline />}
        {source && (
          <div className="flex items-center gap-2 text-sm">
            <RepoAvatar remote={source.remote} name={source.repo} className="size-5" />
            {source.remote?.url ? (
              <a href={source.remote.url} target="_blank" rel="noreferrer" className="font-medium hover:underline">
                {source.repo}
              </a>
            ) : (
              <span className="font-medium">{source.repo}</span>
            )}
            <span className="text-muted-foreground">@ {source.ref} ·</span>
            <CommitLink remote={source.remote} sha={source.commit} />
            <span className="text-muted-foreground">·</span>
            <RemoteHost remote={source.remote} className="flex items-center gap-1 text-muted-foreground" />
          </div>
        )}
      </div>
      <div className="ml-auto flex flex-wrap gap-2">
        <WhereButton workspace={w} unit={s.name} />
        {unit.kind === "service" ? (
          <ServiceActions workspace={w.name} service={unit.state} />
        ) : (
          <ResetResource
            workspace={w.name}
            resource={s.name}
            trigger={
              <Button variant="outline">
                <RotateCcwIcon data-icon="inline-start" />
                Reset
              </Button>
            }
          />
        )}
      </div>
    </div>
  )
}

/** CommitLink is a commit's short hash, linking to its page on the code host when origin is one. */
function CommitLink({ remote, sha }: { remote: c.Remote | undefined; sha: string }) {
  const url = commitURL(remote, sha)

  return url ? (
    <a href={url} target="_blank" rel="noreferrer" className="font-mono text-xs text-muted-foreground hover:underline">
      {sha.slice(0, 7)}
    </a>
  ) : (
    <span className="font-mono text-xs text-muted-foreground">{sha.slice(0, 7)}</span>
  )
}
