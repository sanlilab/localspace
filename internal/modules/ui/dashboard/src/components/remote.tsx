import { ExternalLinkIcon } from "lucide-react"

import { TableCell } from "@/components/ui/table"
import type * as c from "@/types/api"
import { cn } from "cn"

/** hostOf is the host of a URL, or the text itself when it is not one a browser parses, such as a masked secret. */
function hostOf(url: string) {
  try {
    return new URL(url).host || url
  } catch {
    return url
  }
}

/** remoteLabel is how a unit that runs elsewhere reads: remote · staging, or its host when its URL was entered. */
export function remoteLabel(r: c.RemoteUnit) {
  return `remote · ${r.name ?? hostOf(r.url)}`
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
