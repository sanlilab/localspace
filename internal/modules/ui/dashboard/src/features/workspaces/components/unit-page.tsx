import { Skeleton } from "skullet/react"

import { useOwnerId, useWorkspace } from "@/api/workspaces"
import type * as c from "@/types/api"
import { sampleWorkspace } from "@/lib/samples"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { BackLink } from "@/components/back-link"
import { EmptyState } from "@/components/empty-state"
import { UnitHeader } from "@/features/workspaces/components/unit-header"
import { RemoteHeader, RemoteTabs, type RemoteTarget } from "@/features/workspaces/components/remote-unit-page"
import { UnitTabs, type Unit } from "@/features/workspaces/components/unit-tabs"
import { UnitUsage } from "@/features/workspaces/components/unit-usage"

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

/** remoteOf is the unit when it runs elsewhere in the workspace: a service or resource with a remote, or a remote of its own. */
function remoteOf(w: c.Workspace, name: string): RemoteTarget | undefined {
  const s = w.services.find((x) => x.name === name)
  if (s?.remote) {
    return { name, kind: "service", remote: s.remote }
  }

  const r = w.resources.find((x) => x.name === name)
  if (r?.remote) {
    return { name, kind: "resource", what: r.kind, remote: r.remote }
  }

  const top = w.external?.find((x) => x.name === name)

  return top ? { name, kind: "remote", remote: top } : undefined
}

interface UnitPageProps {
  /** name is the workspace; unit the service or resource of it. */
  name: string
  unit: string
  tab: string
  onTab: (tab: string) => void
}

/** UnitPage is one service or resource: how it runs, what it uses, its logs now and before, and its source. */
export function UnitPage({ name, unit: unitName, tab, onTab }: UnitPageProps) {
  const workspace = useWorkspace(name)
  const ownerOf = useOwnerId(workspace.data?.id ?? "")

  if (workspace.error) {
    return <EmptyState title={name}>{workspace.error.message}</EmptyState>
  }

  if (workspace.data === undefined) {
    return (
      <Skeleton loading label={`Loading ${unitName}`}>
        <UnitHeader workspace={sampleWorkspace} unit={sampleUnit} source={sampleWorkspace.sources[0]} />
        <UnitUsage owner="" unit={sampleUnit} />
      </Skeleton>
    )
  }

  const w = workspace.data
  const remote = remoteOf(w, unitName)

  if (remote) {
    return (
      <>
        <BackLink to="/workspaces/$name" params={{ name }}>
          {name}
        </BackLink>
        <RemoteHeader workspace={w} target={remote} />
        <RemoteTabs workspace={w} target={remote} tab={tab} onTab={onTab} />
      </>
    )
  }

  const unit = find(w, unitName)
  if (unit === undefined) {
    return <EmptyState title={unitName}>{`${w.name} has no service, resource or remote ${unitName}.`}</EmptyState>
  }

  const sharedName = unit.state.shared
  const owner = ownerOf(sharedName)
  const source = unit.kind === "service" ? w.sources.find((s) => s.services.includes(unitName)) : undefined

  return (
    <>
      <BackLink to="/workspaces/$name" params={{ name }}>
        {name}
      </BackLink>
      <UnitHeader workspace={w} unit={unit} source={source} />
      <UnitUsage owner={owner} unit={unit} />
      {sharedName && (
        <Alert>
          <AlertDescription>
            {unitName} runs in the shared instance {sharedName}, which several workspaces use: its logs and runs are the
            instance&apos;s, and it stops when no workspace that uses it is up.
          </AlertDescription>
        </Alert>
      )}
      <UnitTabs workspace={w} unit={unit} tab={tab} onTab={onTab} />
    </>
  )
}
