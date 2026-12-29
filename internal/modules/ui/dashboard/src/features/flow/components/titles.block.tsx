import { Link } from "@tanstack/react-router"
import type { Node, NodeProps } from "@xyflow/react"
import {
  ArrowUpRightIcon,
  BoxesIcon,
  CloudIcon,
  DatabaseIcon,
  GitBranchIcon,
  GlobeIcon,
  HardDriveIcon,
  ServerIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react"
import type { ReactNode } from "react"

import { StatusBadge } from "@/components/status-badge"
import { OpenButton } from "@/features/flow/components/open-button.block"
import { sharedParts } from "@/features/flow/utils/shared-parts.util"
import type { GroupData, LaneData, PlaceData, ServerData } from "@/features/flow/utils/layout"
import { cn } from "cn"

interface LaneLabelProps {
  icon: LucideIcon
  /** color is the color of the text and the icon. */
  color: string
  children: ReactNode
}

/** LaneLabel is the title of a lane. */
function LaneLabel({ icon: Icon, color, children }: LaneLabelProps) {
  return (
    <div
      className={cn(
        "mt-2 ml-2 flex items-center gap-1.5 rounded-md bg-background px-1.5 py-0.5 text-xs font-medium",
        color
      )}
    >
      <Icon className="size-3.5 shrink-0" />
      {children}
    </div>
  )
}

/** LaneTitle names a lane of services or resources. */
function LaneTitle({ data }: NodeProps<Node<LaneData>>) {
  return data.lane === "services" ? (
    <LaneLabel icon={ServerIcon} color="text-sky-600 dark:text-sky-400">
      Services
    </LaneLabel>
  ) : (
    <LaneLabel icon={DatabaseIcon} color="text-violet-600 dark:text-violet-400">
      Resources
    </LaneLabel>
  )
}

/** PlaceTitle names the lane of a remote, or of the external parts. */
function PlaceTitle({ data }: NodeProps<Node<PlaceData>>) {
  const { kind, name } = data.place

  return kind === "remote" ? (
    <LaneLabel icon={CloudIcon} color="text-pink-600 dark:text-pink-400">
      <span className="truncate">{name}</span>
      <span className="font-normal text-muted-foreground">remote</span>
    </LaneLabel>
  ) : (
    <LaneLabel icon={GlobeIcon} color="text-slate-600 dark:text-slate-300">
      {name}
    </LaneLabel>
  )
}

/** ServerTitle names the server of a frame. */
function ServerTitle({ data }: NodeProps<Node<ServerData>>) {
  return (
    <div className="mt-1.5 ml-1 flex items-center gap-1.5 rounded-md bg-background px-1.5 py-0.5 text-[11px] text-muted-foreground">
      <HardDriveIcon className={cn("size-3 shrink-0", data.shared && "text-violet-500")} />
      <span className="truncate">{data.server.name}</span>
    </div>
  )
}

const iconColors = {
  workspace: "bg-indigo-500/15 text-indigo-600",
  shared: "bg-emerald-500/15 text-emerald-600",
}

interface TitleProps {
  icon: LucideIcon
  kind: keyof typeof iconColors
  name: string
  /** children follow the name and the kind. */
  children?: ReactNode
  /** below is a second line. */
  below?: ReactNode
}

/** Title is the title of a box: its icon, its name, and the word for what it is. */
function Title({ icon: Icon, kind, name, children, below }: TitleProps) {
  return (
    <div className="mt-2 ml-2.5 rounded-md bg-background px-1.5 py-1">
      <div className="flex items-center gap-2">
        <span className={cn("flex size-6 shrink-0 items-center justify-center rounded-md", iconColors[kind])}>
          <Icon className="size-3.5" />
        </span>
        <span className="truncate text-sm font-semibold">{name}</span>
        <span className="text-xs text-muted-foreground">{kind}</span>
        {children}
      </div>
      {below}
    </div>
  )
}

/** GroupTitle names a workspace, or a shared instance with its branch and the workspaces that use it. */
function GroupTitle({ data }: NodeProps<Node<GroupData>>) {
  const { group } = data

  if (group.kind === "shared") {
    const { service, ref } = sharedParts(group.name)

    return (
      <Title
        icon={UsersIcon}
        kind="shared"
        name={service}
        below={
          <p className="flex items-center gap-1 pt-0.5 text-xs text-muted-foreground">
            <GitBranchIcon className="size-3 shrink-0" />
            <span className="truncate">
              {ref} · used by {group.users?.join(", ") ?? "no workspace"}
            </span>
          </p>
        }
      >
        <StatusBadge status={group.status} />
      </Title>
    )
  }

  return (
    <Title icon={BoxesIcon} kind="workspace" name={group.name}>
      <StatusBadge status={group.status} />
      <OpenButton label={`Open ${group.name}`}>
        <Link to="/workspaces/$name" params={{ name: group.name }}>
          <ArrowUpRightIcon />
        </Link>
      </OpenButton>
    </Title>
  )
}

// Each is the type of its frame with -title, as the layout names them.
export const titleTypes = {
  "box-title": GroupTitle,
  "lane-title": LaneTitle,
  "place-title": PlaceTitle,
  "server-title": ServerTitle,
}
