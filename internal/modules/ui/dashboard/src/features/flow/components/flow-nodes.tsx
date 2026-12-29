import { Link } from "@tanstack/react-router"
import { Handle, Position, type Node, type NodeProps } from "@xyflow/react"
import { ArrowUpRightIcon, CloudIcon, GlobeIcon } from "lucide-react"

import { UnitAvatar, remoteLogo } from "@/components/framework-logo"
import { HealthBadge } from "@/components/health-badge"
import { remoteLabel } from "@/components/remote"
import { frameTypes } from "@/features/flow/components/frames.block"
import { OpenButton } from "@/features/flow/components/open-button.block"
import { titleTypes } from "@/features/flow/components/titles.block"
import {
  live,
  proxyWidth,
  rem,
  unitHeight,
  unitWidth,
  type ProxyData,
  type UnitData,
} from "@/features/flow/utils/layout"
import { placeOf } from "@/features/flow/utils/outside.util"
import { cn } from "cn"

/** ProxyCard is where requests to public URLs enter, before the proxy hands them to a service. */
function ProxyCard({ data, selected }: NodeProps<Node<ProxyData>>) {
  const { proxy } = data

  return (
    <div
      className={cn(
        "flex items-center gap-2.5 rounded-lg border-2 border-amber-500/50 bg-amber-50 px-3 shadow-sm dark:bg-amber-500/10",
        selected && "ring-2 ring-amber-500"
      )}
      style={{ width: rem(proxyWidth), height: rem(unitHeight) }}
    >
      <span className="relative flex size-7 items-center justify-center rounded-md bg-amber-500/15 text-amber-600">
        <GlobeIcon className="size-4" />
        <span
          className={cn(
            "absolute -right-0.5 -bottom-0.5 size-2 rounded-full ring-2 ring-amber-50 dark:ring-transparent",
            proxy.status === "running" ? "bg-emerald-500" : "bg-zinc-400"
          )}
        >
          <span className="sr-only">{proxy.status}</span>
        </span>
      </span>
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">
          Proxy <span className="font-normal text-muted-foreground">· {proxy.name}</span>
        </div>
        <div className="truncate font-mono text-[11px] text-muted-foreground">{proxy.address}</div>
      </div>
      <Handle type="source" position={Position.Bottom} className="opacity-0" />
    </div>
  )
}

/** UsesRemote marks a service that uses a remote, with the names of its remotes. */
function UsesRemote({ names }: { names: string[] }) {
  const text = names.join(", ")

  return (
    <span
      title={`Uses a remote: ${text}`}
      className="flex h-4 max-w-20 shrink-0 items-center gap-1 rounded-full bg-pink-500/15 px-1.5 text-[10px] font-medium text-pink-700 dark:text-pink-300"
    >
      <CloudIcon className="size-2.5 shrink-0" />
      <span className="truncate">{text}</span>
    </span>
  )
}

/**
 * UnitCard is a service or resource: its logo, its name and where it answers, the remotes that it uses, and a button
 * to its page. One that runs elsewhere is a cloud with its URL; in the box of a workspace, its card is dashed.
 */
function UnitCard({ data, selected }: NodeProps<Node<UnitData>>) {
  const { node, group, remotes } = data
  const { remote } = node
  // The box of a remote says where its cards run; a card in a workspace says it itself.
  const label = remote && !placeOf(node) ? remoteLabel(remote) : undefined
  // A part that reaches another workspace's service names it above, so its address here is only where it answers.
  const address = [remote?.workspace ? remote.url : node.address, ...(node.aliases ?? [])].filter(Boolean).join(" · ")

  return (
    <div
      className={cn(
        "flex items-center gap-2.5 rounded-lg border bg-card pr-1 pl-3 shadow-sm",
        label !== undefined && "border-dashed border-sky-500/60",
        selected && "ring-2 ring-sky-500"
      )}
      style={{ width: rem(unitWidth), height: rem(unitHeight) }}
    >
      <Handle type="target" position={Position.Top} className="opacity-0" />
      <UnitAvatar framework={remote ? remoteLogo : node.framework} run={node.run} status={node.status} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5 text-sm font-medium">
          <span className="truncate">{node.name}</span>
          <HealthBadge
            health={node.health}
            reason={node.healthReason}
            restarts={node.restarts}
            className="h-4 px-1 text-[10px]"
          />
        </div>
        {remote && (
          <div className="truncate text-[11px] text-muted-foreground">
            {[label, remote.status === "remote" ? undefined : remote.status].filter(Boolean).join(" · ")}
          </div>
        )}
        {/* A unit that does not answer says so in words too, not only by its dot's color. */}
        <div className="flex items-center gap-1.5">
          <span className="truncate font-mono text-[11px] text-muted-foreground" title={address}>
            {live(node.status) || remote ? address : [node.status, address].filter(Boolean).join(" · ")}
          </span>
          {remotes && <UsesRemote names={remotes} />}
        </div>
      </div>
      {group.kind === "workspace" && (
        <OpenButton label={`Open ${node.name}`}>
          <Link to="/workspaces/$name/units/$unit" params={{ name: group.name, unit: node.name }}>
            <ArrowUpRightIcon />
          </Link>
        </OpenButton>
      )}
      <Handle type="source" position={Position.Bottom} className="opacity-0" />
    </div>
  )
}

export const nodeTypes = { ...frameTypes, ...titleTypes, unit: UnitCard, proxy: ProxyCard }
