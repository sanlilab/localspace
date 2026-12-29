import { Link } from "@tanstack/react-router"
import { Handle, Position, type Node, type NodeProps } from "@xyflow/react"
import {
  ArrowUpRightIcon,
  BoxesIcon,
  CloudIcon,
  DatabaseIcon,
  GlobeIcon,
  HardDriveIcon,
  ServerIcon,
  UsersIcon,
} from "lucide-react"

import { UnitAvatar, remoteLogo } from "@/components/framework-logo"
import { remoteLabel } from "@/components/remote"
import { HealthBadge } from "@/components/health-badge"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import {
  live,
  proxyWidth,
  rem,
  unitHeight,
  unitWidth,
  type GroupData,
  type LaneData,
  type PlaceData,
  type ProxyData,
  type ServerData,
  type UnitData,
} from "@/features/flow/utils/layout"
import { placeOf } from "@/features/flow/utils/outside.util"
import { cn } from "cn"

/** LaneFrame is the services or the resources half of a box, labelled. */
function LaneFrame({ data }: NodeProps<Node<LaneData>>) {
  const services = data.lane === "services"

  return (
    <div className="size-full rounded-lg border border-dashed border-foreground/15 bg-background/60">
      <div
        className={cn(
          "flex items-center gap-1.5 px-3 pt-2.5 text-xs font-medium",
          services ? "text-sky-600 dark:text-sky-400" : "text-violet-600 dark:text-violet-400"
        )}
      >
        {services ? <ServerIcon className="size-3.5" /> : <DatabaseIcon className="size-3.5" />}
        {services ? "Services" : "Resources"}
      </div>
    </div>
  )
}

/** ServerFrame is the server some resources live on: a resource's own instance, or one server holding a database each. */
function ServerFrame({ data }: NodeProps<Node<ServerData>>) {
  return (
    <div
      className={cn(
        "size-full rounded-lg border",
        data.shared ? "border-violet-500/50 bg-violet-500/5" : "border-dashed border-foreground/15"
      )}
    >
      <div className="flex items-center gap-1.5 px-2.5 pt-2 text-[11px] text-muted-foreground">
        <HardDriveIcon className={cn("size-3", data.shared && "text-violet-500")} />
        <span className="truncate">{data.server.name}</span>
      </div>
    </div>
  )
}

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

/** PlaceBox is around what runs on one remote, such as staging, or around the external parts. */
function PlaceBox({ data }: NodeProps<Node<PlaceData>>) {
  const remote = data.place.kind === "remote"
  const Icon = remote ? CloudIcon : GlobeIcon

  return (
    <div
      className={cn(
        "size-full rounded-xl border-2 border-dashed",
        remote ? "border-pink-500/40 bg-pink-500/5" : "border-slate-500/40 bg-slate-500/5"
      )}
    >
      <div className="flex items-center gap-2 px-4 pt-3">
        <span
          className={cn(
            "flex size-6 shrink-0 items-center justify-center rounded-md",
            remote
              ? "bg-pink-500/15 text-pink-600 dark:text-pink-400"
              : "bg-slate-500/15 text-slate-600 dark:text-slate-300"
          )}
        >
          <Icon className="size-3.5" />
        </span>
        <span className="truncate text-sm font-semibold">{data.place.name}</span>
        {remote && <span className="text-xs text-muted-foreground">remote</span>}
      </div>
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

/** GroupBox is a workspace's box, or a shared instance's, titled with its name and status. */
function GroupBox({ data }: NodeProps<Node<GroupData>>) {
  const { group } = data
  const shared = group.kind === "shared"

  return (
    <div
      className={cn(
        "size-full rounded-xl border-2",
        shared
          ? "border-dashed border-emerald-500/50 bg-emerald-500/5"
          : "border-indigo-500/40 bg-indigo-500/5 dark:bg-indigo-500/10"
      )}
    >
      <div className="flex items-center gap-2 px-4 pt-3">
        <span
          className={cn(
            "flex size-6 items-center justify-center rounded-md",
            shared ? "bg-emerald-500/15 text-emerald-600" : "bg-indigo-500/15 text-indigo-600"
          )}
        >
          {shared ? <UsersIcon className="size-3.5" /> : <BoxesIcon className="size-3.5" />}
        </span>
        <span className="text-sm font-semibold whitespace-nowrap">{group.name}</span>
        {!shared && <span className="text-xs text-muted-foreground">workspace</span>}
        <StatusBadge status={group.status} />
        {!shared && (
          <OpenButton label={`Open ${group.name}`}>
            <Link to="/workspaces/$name" params={{ name: group.name }}>
              <ArrowUpRightIcon />
            </Link>
          </OpenButton>
        )}
      </div>
      {shared && (
        <p className="truncate px-4 pt-0.5 text-xs text-muted-foreground">
          shared by {group.users?.join(", ") ?? "no workspace"}
        </p>
      )}
    </div>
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

/** OpenButton is a small icon link to a page, named in its tooltip. */
function OpenButton({ label, children }: { label: string; children: React.ReactElement }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="icon-xs" aria-label={label} className="ml-auto text-muted-foreground" asChild>
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}

// "box", not React Flow's built-in "group", which draws its own frame around ours.
export const nodeTypes = {
  box: GroupBox,
  lane: LaneFrame,
  place: PlaceBox,
  server: ServerFrame,
  unit: UnitCard,
  proxy: ProxyCard,
}
