import { ExternalLinkIcon } from "lucide-react"
import { Skeleton } from "skullet/react"

import { commitURL } from "@/components/repo-source"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { useCommit } from "@/features/workspaces/api/sources"
import { cn } from "@/lib/utils"
import type * as c from "@/types/api"
import { formatSince } from "@/utils/time"

const sample: c.CommitDetail = {
  sha: "0000000",
  author: "someone",
  at: new Date(0).toISOString(),
  subject: "a commit",
  body: "",
  files: [{ path: "src/main.go", added: 10, deleted: 2 }],
  patch: "diff --git a/src/main.go b/src/main.go\n@@ -1 +1 @@\n-old\n+new",
}

interface CommitDialogProps {
  workspace: string
  service: string
  remote: c.Remote | undefined
  /** sha is the commit shown; undefined closes the dialog. */
  sha: string | undefined
  onClose: () => void
}

/** CommitDialog shows one commit of a service's source, `lo commit`: its message, the files it changed and its patch. */
export function CommitDialog({ workspace, service, remote, sha, onClose }: CommitDialogProps) {
  const commit = useCommit(workspace, service, sha)
  const url = sha === undefined ? undefined : commitURL(remote, sha)

  return (
    <Dialog
      open={sha !== undefined}
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      {/* The dialog scrolls as a whole; the skeleton between it and the body gives no height to share out. */}
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-5xl">
        {commit.error ? (
          <Alert variant="destructive">
            <AlertDescription>{commit.error.message}</AlertDescription>
          </Alert>
        ) : (
          <Skeleton data={commit.data} sample={sample} label="Loading the commit">
            {(d) => <CommitBody commit={d} url={url} />}
          </Skeleton>
        )}
      </DialogContent>
    </Dialog>
  )
}

function CommitBody({ commit: d, url }: { commit: c.CommitDetail; url: string | undefined }) {
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <DialogHeader>
        <DialogTitle className="pr-8">{d.subject}</DialogTitle>
        <DialogDescription>
          <span className="font-mono">{d.sha.slice(0, 7)}</span> · {d.author} ·{" "}
          <span title={new Date(d.at).toLocaleString()}>{formatSince(d.at)}</span>
        </DialogDescription>
      </DialogHeader>
      {url && (
        <Button variant="outline" size="sm" className="self-start" asChild>
          <a href={url} target="_blank" rel="noreferrer">
            <ExternalLinkIcon data-icon="inline-start" />
            Open on its host
          </a>
        </Button>
      )}
      {d.body && <p className="text-sm whitespace-pre-wrap text-muted-foreground">{d.body}</p>}
      <ul className="flex flex-col gap-1 text-sm">
        {d.files.map((f) => (
          <li key={f.path} className="flex items-center gap-3">
            <span className="min-w-0 flex-1 truncate font-mono text-xs">{f.path}</span>
            {f.binary === true ? (
              <span className="text-xs text-muted-foreground">binary</span>
            ) : (
              <span className="font-mono text-xs tabular-nums">
                <span className="text-emerald-600 dark:text-emerald-400">+{f.added}</span>{" "}
                <span className="text-red-600 dark:text-red-400">−{f.deleted}</span>
              </span>
            )}
          </li>
        ))}
      </ul>
      <Patch patch={d.patch} truncated={d.truncated === true} />
    </div>
  )
}

/** lineTone colors a patch line as code hosts do: added green, deleted red, hunk headers blue, file headers muted. */
function lineTone(line: string) {
  if (line.startsWith("+++") || line.startsWith("---") || line.startsWith("diff ") || line.startsWith("index ")) {
    return "text-muted-foreground"
  }
  if (line.startsWith("+")) {
    return "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
  }
  if (line.startsWith("-")) {
    return "bg-red-500/10 text-red-700 dark:text-red-400"
  }

  return line.startsWith("@@") ? "text-sky-600 dark:text-sky-400" : undefined
}

function Patch({ patch, truncated }: { patch: string; truncated: boolean }) {
  return (
    <div className="overflow-x-auto rounded-md border font-mono text-xs">
      {patch.split("\n").map((line, i) => (
        // Lines repeat, so their place is their key; the patch never reorders.
        // oxlint-disable-next-line react/no-array-index-key
        <div key={i} className={cn("px-3 whitespace-pre", lineTone(line))}>
          {line || " "}
        </div>
      ))}
      {truncated && (
        <div className="px-3 py-2 text-muted-foreground">The patch is longer; lo commit shows all of it.</div>
      )}
    </div>
  )
}
