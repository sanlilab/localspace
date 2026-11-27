import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon } from "lucide-react"
import { Skeleton } from "skullet/react"

import { useSharedInstances, useWorkspace } from "@/api/workspaces"
import type * as c from "@/types/api"
import { sampleWorkspace } from "@/lib/samples"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { UnitHeader } from "@/features/workspaces/components/unit-header"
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
  const shared = useSharedInstances()

  if (workspace.error) {
    return <Missing title={name} detail={workspace.error.message} />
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
