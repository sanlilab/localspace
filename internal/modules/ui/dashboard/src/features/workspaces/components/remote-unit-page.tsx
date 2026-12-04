import { ServiceLogo, remoteLogo } from "@/components/framework-logo"
import { LinkedService, RemoteLink, pickText, remoteLabel, sourceNote } from "@/components/remote"
import { StatusBadge } from "@/components/status-badge"
import { TabCard } from "@/components/tab-card"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { SourceButton, WhereButton } from "@/features/workspaces/components/where-button"
import { ResourceUsedByTab, ServiceUsedByTab } from "@/features/workspaces/components/unit-resources-tab"
import type * as c from "@/types/api"

/** RemoteTarget is a unit of a workspace that runs elsewhere: a service or resource that uses a remote, or a remote of its own. */
export interface RemoteTarget {
  name: string
  /** kind says what the remote stands for here; a remote of the template that has no local counterpart is "remote". */
  kind: "service" | "resource" | "remote"
  /** what is the resource's kind, such as postgres; empty for the others. */
  what?: string
  remote: c.RemoteUnit
}

/** RemoteHeader is the top of a remote's page: its name, how it is doing, what it stands for and where it answers. */
export function RemoteHeader({ workspace, target }: { workspace: c.Workspace; target: RemoteTarget }) {
  const { remote } = target
  const stands = { service: "Service", resource: target.what ?? "Resource", remote: "" }[target.kind]

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-start gap-4">
        <div className="grid size-12 place-items-center rounded-xl border border-dashed bg-muted">
          <ServiceLogo framework={remoteLogo} className="size-7" />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex items-center gap-3">
            <h1 className="font-heading text-2xl font-semibold">{target.name}</h1>
            <StatusBadge status={remote.status} />
          </div>
          <p className="text-sm text-muted-foreground">
            {stands ? `${stands} · ` : ""}
            {remoteLabel(remote)}
          </p>
          {remote.workspace && <LinkedService remote={remote} className="max-w-none text-sm" />}
          {remote.url && <RemoteLink remote={remote} className="max-w-none text-sm" />}
          {target.kind === "remote" && <p className="text-xs text-muted-foreground">{sourceNote(remote)}</p>}
        </div>
        <div className="ml-auto">
          {target.kind === "remote" ? (
            <SourceButton workspace={workspace} part={target.name} />
          ) : (
            <WhereButton workspace={workspace} unit={target.name} />
          )}
        </div>
      </div>
      <Alert>
        <AlertDescription>
          {remote.workspace
            ? `${target.name} reaches ${remote.workspace}/${remote.service ?? ""}, a service of another workspace. Start and stop it in that workspace.`
            : `${target.name} runs elsewhere. localspace never starts, stops or removes it, and keeps no logs, terminal or commits for it.`}
        </AlertDescription>
      </Alert>
      {remote.problem && (
        <Alert variant="destructive">
          <AlertDescription>{remote.problem}</AlertDescription>
        </Alert>
      )}
    </div>
  )
}

/** RemoteTabs are the attributes of a remote and the units that use it. */
export function RemoteTabs({
  workspace,
  target,
  tab,
  onTab,
}: {
  workspace: c.Workspace
  target: RemoteTarget
  tab: string
  onTab: (tab: string) => void
}) {
  return (
    <Tabs value={tab === "used-by" ? tab : "details"} onValueChange={onTab}>
      <TabsList>
        <TabsTrigger value="details">Attributes</TabsTrigger>
        <TabsTrigger value="used-by">Used by</TabsTrigger>
      </TabsList>
      <TabsContent value="details">
        <TabCard flush>
          <Attributes remote={target.remote} />
        </TabCard>
      </TabsContent>
      <TabsContent value="used-by">
        <TabCard flush>
          {target.kind === "resource" ? (
            <ResourceUsedByTab workspace={workspace} name={target.name} />
          ) : (
            <ServiceUsedByTab workspace={workspace} name={target.name} />
          )}
        </TabCard>
      </TabsContent>
    </Tabs>
  )
}

/** Attributes lists what references read from a remote: its URL, then the attributes it lists, secrets masked. */
function Attributes({ remote }: { remote: c.RemoteUnit }) {
  const attrs = Object.entries(remote.attrs ?? {}).toSorted(([a], [b]) => a.localeCompare(b))

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Attribute</TableHead>
          <TableHead>Value</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {remote.workspace && (
          <TableRow>
            <TableCell className="font-mono text-xs">service</TableCell>
            <TableCell>
              <LinkedService remote={remote} className="max-w-none" />
            </TableCell>
          </TableRow>
        )}
        {remote.source !== undefined && (
          <>
            <TableRow>
              <TableCell className="font-mono text-xs">source</TableCell>
              <TableCell className="font-mono text-xs">{remote.source}</TableCell>
            </TableRow>
            <TableRow>
              <TableCell className="font-mono text-xs">set to</TableCell>
              <TableCell className="font-mono text-xs">{pickText(remote)}</TableCell>
            </TableRow>
          </>
        )}
        {remote.url && (
          <TableRow>
            <TableCell className="font-mono text-xs">url</TableCell>
            <TableCell>
              <RemoteLink remote={remote} className="max-w-none" />
            </TableCell>
          </TableRow>
        )}
        {attrs.map(([name, value]) => (
          <TableRow key={name}>
            <TableCell className="font-mono text-xs">{name}</TableCell>
            <TableCell className="font-mono text-xs">{value}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
