import { useQuery } from "@tanstack/react-query"
import { getRouteApi, Link, useNavigate } from "@tanstack/react-router"
import { ArrowLeftIcon, ExternalLinkIcon, PlayIcon, RotateCcwIcon, RotateCwIcon, SquareIcon } from "lucide-react"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { sampleWorkspace } from "@/api/samples"
import { formatBytes, formatCPU, useUsage } from "@/api/usage"
import { Confirm } from "@/components/confirm"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { ImageSource } from "@/components/image-source"
import { Sparkline } from "@/components/sparkline"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Spinner } from "@/components/ui/spinner"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Stat } from "@/components/usage-cards"
import { chartTop } from "@/components/usage-cell"
import { TabCard } from "@/components/tab-card"
import { useAct } from "@/lib/act"
import { formatSince } from "@/lib/time"
import { CommitsTab } from "@/pages/unit/commits"
import { HistoryTab } from "@/pages/unit/history"
import { LogStream } from "@/pages/workspace/logs"
import { ShellView } from "@/components/shell-view"
import { EnvDialog } from "@/pages/workspace/services"
import { OpenIn } from "@/components/open-in"

const route = getRouteApi("/workspaces/$name/units/$unit")

/** A unit is a service or a resource of a workspace, with what the page shows for either. */
type Unit = { kind: "service"; state: c.ServiceState } | { kind: "resource"; state: c.ResourceState }

/** sampleUnit stands in for the unit while its workspace loads, for the skeleton's shape. */
const sampleUnit: Unit = { kind: "service", state: sampleWorkspace.services[0] }

function find(w: c.Workspace, name: string): Unit | undefined {
  const s = w.services.find((x) => x.name === name)
  if (s) {
    return { kind: "service", state: s }
  }

  const r = w.resources.find((x) => x.name === name)

  return r ? { kind: "resource", state: r } : undefined
}

/** UnitPage is one service or resource: how it runs, what it uses, its logs now and before, and its source. */
export function UnitPage() {
  const { name, unit: unitName } = route.useParams()
  const { tab = "logs" } = route.useSearch()
  const navigate = useNavigate()
  const workspace = useQuery({
    queryKey: keys.workspace(name),
    queryFn: () => api.workspace(name),
  })
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })

  if (workspace.error) {
    return <Missing title={name} detail={workspace.error.message} />
  }

  if (workspace.data === undefined) {
    return (
      <Skeleton loading label={`Loading ${unitName}`}>
        <Header workspace={sampleWorkspace} unit={sampleUnit} source={sampleWorkspace.sources[0]} />
        <UnitUsage owner="" unit={sampleUnit} />
      </Skeleton>
    )
  }

  const w = workspace.data
  const unit = find(w, unitName)
  if (unit === undefined) {
    return <Missing title={unitName} detail={`${w.name} has no service or resource ${unitName}.`} />
  }

  const sharedName = unit.state.shared
  const owner = sharedName ? (shared.data?.find((i) => `${i.service}@${i.ref}` === sharedName)?.id ?? "") : w.id
  const source = unit.kind === "service" ? w.sources.find((s) => s.services.includes(unitName)) : undefined

  return (
    <>
      <Link
        to="/workspaces/$name"
        params={{ name }}
        className="flex items-center gap-1.5 self-start text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeftIcon className="size-4" />
        {name}
      </Link>
      <Header workspace={w} unit={unit} source={source} />
      <UnitUsage owner={owner} unit={unit} />
      {sharedName ? (
        <Alert>
          <AlertDescription>
            {unitName} runs in the shared instance {sharedName}, which several workspaces use; its logs and source
            belong to that instance.
          </AlertDescription>
        </Alert>
      ) : (
        <Tabs
          value={tab}
          onValueChange={(t) => {
            void navigate({
              to: "/workspaces/$name/units/$unit",
              params: { name, unit: unitName },
              search: { tab: t },
              replace: true,
            })
          }}
        >
          <TabsList>
            <TabsTrigger value="logs">Logs</TabsTrigger>
            <TabsTrigger value="history">Earlier runs</TabsTrigger>
            {unit.kind === "service" && <TabsTrigger value="commits">Commits</TabsTrigger>}
            {unit.kind === "service" && (
              <TabsTrigger value="terminal">
                {unit.state.run === "container" ? "Container terminal" : "Terminal"}
              </TabsTrigger>
            )}
          </TabsList>
          <TabsContent value="logs">
            <TabCard>
              <LogStream key={unitName} url={api.logsURL(name, [unitName], true)} showUnit={false} />
            </TabCard>
          </TabsContent>
          <TabsContent value="history">
            <TabCard flush>
              <HistoryTab workspace={name} unit={unitName} />
            </TabCard>
          </TabsContent>
          {unit.kind === "service" && (
            <TabsContent value="commits">
              <TabCard flush>
                <CommitsTab workspace={name} service={unitName} />
              </TabCard>
            </TabsContent>
          )}
          {unit.kind === "service" && (
            <TabsContent value="terminal">
              <TabCard>
                <ShellView workspace={name} service={unitName} container={unit.state.run === "container"} />
              </TabCard>
            </TabsContent>
          )}
        </Tabs>
      )}
    </>
  )
}

function Missing({ title, detail }: { title: string; detail: string }) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{title}</EmptyTitle>
        <EmptyDescription>{detail}</EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}

function Header({ workspace: w, unit, source }: { workspace: c.Workspace; unit: Unit; source: c.Source | undefined }) {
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
          {s.startedAt && <span className="text-sm text-muted-foreground">{formatSince(s.startedAt)}</span>}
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
            <span className="text-muted-foreground">
              @ {source.ref} · {source.commit.slice(0, 7)}
            </span>
          </div>
        )}
      </div>
      <div className="ml-auto flex flex-wrap gap-2">
        {unit.kind === "service" ? (
          <ServiceActions workspace={w.name} service={unit.state} />
        ) : (
          <Confirm
            title={`Reset ${s.name}?`}
            description="It re-creates the resource from its seed; everything written to it is lost."
            action="Reset"
            run={async () => {
              await api.reset(w.name, s.name)

              return `${s.name} reset from its seed`
            }}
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

function ServiceActions({ workspace, service: s }: { workspace: string; service: c.ServiceState }) {
  const up = useAct(
    () => api.up(workspace, [s.name]),
    (r) => (r.failed.includes(s.name) ? `${s.name} failed` : `${s.name} is running`)
  )
  const down = useAct(
    () => api.down(workspace, [s.name]),
    () => `${s.name} stopped`
  )
  const restart = useAct(
    () => api.restart(workspace, s.name),
    (r) => (r.failed.includes(s.name) ? `${s.name} failed` : `${s.name} restarted`)
  )
  const busy = up.isPending || down.isPending || restart.isPending
  const running = s.status === "running"

  return (
    <>
      {s.publicUrl && (
        <Button variant="outline" asChild>
          <a href={s.publicUrl} target="_blank" rel="noreferrer">
            <ExternalLinkIcon data-icon="inline-start" />
            Open
          </a>
        </Button>
      )}
      {!s.shared && <OpenIn workspace={workspace} service={s.name} labeled />}
      <EnvDialog workspace={workspace} service={s.name} />
      {running ? (
        <>
          <Button
            variant="outline"
            disabled={busy || Boolean(s.shared)}
            onClick={() => {
              restart.mutate()
            }}
          >
            {restart.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <RotateCwIcon data-icon="inline-start" className="text-amber-600" />
            )}
            Restart
          </Button>
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => {
              down.mutate()
            }}
          >
            {down.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <SquareIcon data-icon="inline-start" className="text-red-600" />
            )}
            Stop
          </Button>
        </>
      ) : (
        <Button
          disabled={busy || Boolean(s.shared)}
          onClick={() => {
            up.mutate()
          }}
        >
          {up.isPending ? (
            <Spinner data-icon="inline-start" />
          ) : (
            <PlayIcon data-icon="inline-start" className="text-emerald-400" />
          )}
          Start
        </Button>
      )}
    </>
  )
}

const peak = (values: number[]) => Math.max(0, ...values)
const mean = (values: number[]) => (values.length > 0 ? values.reduce((a, v) => a + v, 0) / values.length : 0)

/** UnitUsage is what the unit uses now and over the last two minutes. */
function UnitUsage({ owner, unit }: { owner: string; unit: Unit }) {
  const usage = useUsage()
  const cpu = usage.unit(owner, unit.state.name, "cpu")
  const memory = usage.unit(owner, unit.state.name, "memory")
  const limit = usage.limit(owner, unit.state.name)

  return (
    <div className="grid gap-4 md:grid-cols-2">
      <Stat
        label="CPU"
        metric="cpu"
        value={formatCPU(cpu.latest)}
        detail={`average ${formatCPU(mean(cpu.values))} · peak ${formatCPU(peak(cpu.values))} · 100% is one core`}
        chart={<Sparkline values={cpu.values} floor={chartTop(cpu)} width={220} height={48} />}
      />
      <Stat
        label="Memory"
        metric="memory"
        value={formatBytes(memory.latest)}
        detail={`peak ${formatBytes(peak(memory.values))}${limit === undefined ? "" : ` · limit ${formatBytes(limit)}`}`}
        chart={<Sparkline values={memory.values} floor={chartTop(memory)} width={220} height={48} />}
      />
    </div>
  )
}
