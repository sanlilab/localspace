import { useNavigate } from "@tanstack/react-router"
import { ArrowRightLeftIcon, PlayIcon, SquareIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { BusyIcon } from "@/components/ui/spinner"
import { MovedNotice } from "@/features/workspaces/components/public-url"
import { RemoveWorkspace } from "@/features/workspaces/components/remove-workspace-dialog"
import { WorkspaceUsage } from "@/features/workspaces/components/usage-cards"
import { useAct } from "@/hooks/use-act"
import { api } from "@/lib/api-client"
import type * as c from "@/types/api"

/** WorkspaceHeader is the workspace's name, status and actions over its usage. */
export function WorkspaceHeader({ workspace: w }: { workspace: c.Workspace }) {
  return (
    <>
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-3">
            <h1 className="font-heading text-2xl font-semibold">{w.name}</h1>
            <StatusBadge status={w.status} />
          </div>
          <p className="text-sm text-muted-foreground">
            {w.template} · {w.mode} mode · id {w.id}
          </p>
        </div>
        <WorkspaceActions name={w.name} />
      </div>
      <MovedNotice workspace={w} />
      <WorkspaceUsage workspace={w} />
    </>
  )
}

/** WorkspaceActions are the header's buttons: lo up, lo down, lo checkout and lo rm. */
function WorkspaceActions({ name }: { name: string }) {
  const navigate = useNavigate()
  const [removing, setRemoving] = useState(false)
  const up = useAct(
    () => api.up(name),
    (r) => (r.failed.length > 0 ? `${r.failed.join(", ")} failed` : `${name} is up`)
  )
  const down = useAct(
    () => api.down(name),
    () => `${name} is down`
  )
  const checkout = useAct(
    () => api.checkout(name),
    (r) => `${r.workspace} now has ${r.ports.map((p) => `${p.unit} on ${String(p.port)}`).join(", ") || "no ports"}`
  )

  return (
    <div className="ml-auto flex flex-wrap gap-2">
      <Button
        disabled={up.isPending}
        onClick={() => {
          up.mutate()
        }}
      >
        <BusyIcon busy={up.isPending} data-icon="inline-start">
          <PlayIcon data-icon="inline-start" />
        </BusyIcon>
        Up
      </Button>
      <Button
        variant="outline"
        disabled={down.isPending}
        onClick={() => {
          down.mutate()
        }}
      >
        <BusyIcon busy={down.isPending} data-icon="inline-start">
          <SquareIcon data-icon="inline-start" />
        </BusyIcon>
        Down
      </Button>
      <Button
        variant="outline"
        disabled={checkout.isPending}
        title="Forward the template's own ports to this workspace"
        onClick={() => {
          checkout.mutate()
        }}
      >
        <BusyIcon busy={checkout.isPending} data-icon="inline-start">
          <ArrowRightLeftIcon data-icon="inline-start" />
        </BusyIcon>
        Checkout ports
      </Button>
      <Button
        variant="destructive"
        onClick={() => {
          setRemoving(true)
        }}
      >
        <Trash2Icon data-icon="inline-start" />
        Remove
      </Button>
      <RemoveWorkspace
        name={name}
        open={removing}
        onOpenChange={setRemoving}
        onRemoved={() => {
          void navigate({ to: "/" })
        }}
      />
    </div>
  )
}
