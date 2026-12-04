import { Link } from "@tanstack/react-router"
import { ExternalLinkIcon } from "lucide-react"

import { TableCell } from "@/components/ui/table"
import * as c from "@/types/api"
import { cn } from "cn"

/** hostOf is the host of a URL, or the text itself when it is not one a browser parses, such as a masked secret. */
function hostOf(url: string) {
  try {
    return new URL(url).host || url
  } catch {
    return url
  }
}

/**
 * remoteLabel is how a unit that runs elsewhere reads: remote · staging, or its host when its URL was entered. An
 * external part reads as the service it reaches in another workspace, or as unresolved.
 */
export function remoteLabel(r: c.RemoteUnit) {
  if (r.workspace) {
    return `workspace · ${r.workspace}/${r.service ?? ""}`
  }

  return r.status === c.UnitUnresolved ? "external · unresolved" : `remote · ${r.name ?? hostOf(r.url)}`
}

/** webURL is url when a browser opens it, which excludes a database URL and one with a masked secret in it. */
function webURL(url: string) {
  try {
    const u = new URL(url)

    return u.protocol === "http:" || u.protocol === "https:" ? u.href : null
  } catch {
    return null
  }
}

/** RemoteLink shows where a remote answers: a link when a browser can open it, else the text; a long URL is cut. */
export function RemoteLink({ remote, className }: { remote: c.RemoteUnit; className?: string }) {
  const href = webURL(remote.url)
  const classes = cn("block max-w-72 truncate font-mono text-xs", className)

  return href ? (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      title={remote.url}
      className={cn(classes, "inline-flex items-center gap-1 hover:underline")}
    >
      <span className="truncate">{remote.url}</span>
      <ExternalLinkIcon className="size-3 shrink-0" />
    </a>
  ) : (
    <span title={remote.url} className={cn(classes, "text-muted-foreground")}>
      {remote.url}
    </span>
  )
}

/** NoUsageCells fill the CPU and memory columns of a row whose unit runs elsewhere, where nothing is measured. */
export function NoUsageCells() {
  return (
    <>
      <TableCell className="text-muted-foreground">–</TableCell>
      <TableCell className="text-muted-foreground">–</TableCell>
    </>
  )
}

/** LinkedService is the service of another workspace that an external part reaches, as a link to its page. */
export function LinkedService({ remote, className }: { remote: c.RemoteUnit; className?: string }) {
  if (!remote.workspace || !remote.service) {
    return null
  }

  return (
    <Link
      to="/workspaces/$name/units/$unit"
      params={{ name: remote.workspace, unit: remote.service }}
      className={cn(
        "block max-w-72 truncate font-mono text-xs underline decoration-dotted underline-offset-2 hover:decoration-solid",
        className
      )}
    >
      {remote.workspace}/{remote.service}
    </Link>
  )
}

/** pickText is what the workspace set an external part to: "auto" when it left the order of the sources. */
export const pickText = (r: c.RemoteUnit) => (r.pick === undefined || r.pick === "" ? "auto" : r.pick)

/** isExternalPart says a remote is an external part that reached a workspace or has no source, not a plain remote. */
export const isExternalPart = (r: c.RemoteUnit) =>
  r.workspace !== undefined || r.source !== undefined || r.problem !== undefined

/** sourceNote says which source of an external part won and what the workspace set it to. */
export function sourceNote(r: c.RemoteUnit) {
  return [r.source === undefined ? undefined : `source ${r.source}`, `set to ${pickText(r)}`]
    .filter(Boolean)
    .join(" · ")
}

/**
 * ExternalCell is where an external part reaches: the linked service of another workspace, its address, the source
 * that won and what was set, or why no source is available.
 */
export function ExternalCell({ remote }: { remote: c.RemoteUnit }) {
  return (
    <div className="flex flex-col gap-0.5">
      <LinkedService remote={remote} />
      {remote.url && <RemoteLink remote={remote} />}
      <span className="max-w-72 truncate text-xs text-muted-foreground" title={sourceNote(remote)}>
        {sourceNote(remote)}
      </span>
      {remote.problem && (
        <span className="max-w-72 text-xs text-destructive" title={remote.problem}>
          {remote.problem}
        </span>
      )}
    </div>
  )
}
