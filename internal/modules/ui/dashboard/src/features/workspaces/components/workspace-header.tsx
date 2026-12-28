import { Link, useNavigate } from "@tanstack/react-router"
import { ArrowRightLeftIcon, PlayIcon, RotateCwIcon, SquareIcon, Trash2Icon, UnplugIcon } from "lucide-react"
import { useState } from "react"

import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { BusyIcon } from "@/components/ui/spinner"
import { CheckoutDialog, ReleaseDialog } from "@/features/workspaces/components/checkout-dialog"
import { MovedNotice } from "@/features/workspaces/components/public-url"
import { RemoveWorkspace } from "@/features/workspaces/components/remove-workspace-dialog"
import { WorkspaceUsage } from "@/features/workspaces/components/usage-cards"
import { useCheckouts } from "@/features/workspaces/api/checkout"
import { useWorkspaceActions } from "@/features/workspaces/api/workspaces"
import type * as c from "@/types/api"
import { workspaceActions } from "@/utils/status"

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
            {w.context !== undefined && (
              <>
                {" · "}
                <Link to="/" search={{ context: w.context }} className="hover:text-foreground hover:underline">
                  context {w.context}
                </Link>
              </>
            )}
          </p>
        </div>
        <WorkspaceActions name={w.name} status={w.status} />
      </div>
      <MovedNotice workspace={w} />
      <WorkspaceUsage workspace={w} />
    </>
  )
}

/**
 * WorkspaceActions are the header's buttons: lo checkout (and --release), lo rm, and those of lo up, lo down and
 * lo restart that change a workspace in this status. An action that runs keeps its button until it ends, though the
 * status has moved on.
 */
function WorkspaceActions({ name, status }: { name: string; status: string }) {
  const navigate = useNavigate()
  const [removing, setRemoving] = useState(false)
  const [checkingOut, setCheckingOut] = useState(false)
  const [releasing, setReleasing] = useState(false)
  const { up, down, restart } = useWorkspaceActions(name)
  const offers = workspaceActions(status)
  const all = useCheckouts().data
  const held: c.Held = {
    ports: all?.ports.filter((h) => h.workspace === name) ?? [],
    aliases: all?.aliases.filter((h) => h.workspace === name) ?? [],
  }
  const heldNames = [...held.ports.map((h) => String(h.port)), ...held.aliases.map((h) => h.host)]

  return (
    <div className="ml-auto flex flex-wrap gap-2">
      {(offers.up || up.isPending) && (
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
      )}
      {(offers.down || down.isPending) && (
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
      )}
      {(offers.restart || restart.isPending) && (
        <Button
          variant="outline"
          disabled={restart.isPending}
          title="Stop every service and resource and start them again in new containers; data stays"
          onClick={() => {
            restart.mutate()
          }}
        >
          <BusyIcon busy={restart.isPending} data-icon="inline-start">
            <RotateCwIcon data-icon="inline-start" />
          </BusyIcon>
          Restart
        </Button>
      )}
      <Button
        variant="outline"
        title="Forward the template's own ports and point its aliases to this workspace, after showing what that takes"
        onClick={() => {
          setCheckingOut(true)
        }}
      >
        <ArrowRightLeftIcon data-icon="inline-start" />
        Checkout
      </Button>
      {heldNames.length > 0 && (
        <Button
          variant="outline"
          title={`Stop forwarding ${heldNames.join(", ")} to this workspace`}
          onClick={() => {
            setReleasing(true)
          }}
        >
          <UnplugIcon data-icon="inline-start" />
          Release checkout
        </Button>
      )}
      <CheckoutDialog name={name} open={checkingOut} onOpenChange={setCheckingOut} />
      <ReleaseDialog held={held} open={releasing} onOpenChange={setReleasing} />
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
