import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { GitBranchIcon, TriangleAlertIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import { useSourceHistory } from "@/features/workspaces/api/sources"
import { CommitDialog } from "@/features/workspaces/components/commit-dialog"
import { sampleHistory } from "@/lib/samples"
import { RepoAvatar } from "@/components/repo-avatar"
import { RemoteHost, RemoteLink } from "@/components/repo-source"
import { Since } from "@/components/since"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"

/** CommitsTab is where a service's code comes from: its branch and checkout, unsaved work, and latest commits. */
export function CommitsTab({ workspace, service }: { workspace: string; service: string }) {
  const history = useSourceHistory(workspace, service)
  const [open, setOpen] = useState<string>()
  const paged = usePaged(history.data?.commits ?? sampleHistory.commits)

  if (history.error) {
    return (
      <Alert variant="destructive">
        <AlertDescription>{history.error.message}</AlertDescription>
      </Alert>
    )
  }

  const loading = history.data === undefined
  const { source, unsaved } = history.data ?? sampleHistory
  const checkout = source.path ?? source.worktree

  return (
    <Skeleton loading={loading} label="Loading commits">
      <div className="flex flex-col gap-4">
        <div className="mx-(--card-spacing) flex flex-wrap items-center gap-x-6 gap-y-2 rounded-lg bg-muted/50 px-3 py-2 text-sm">
          <span className="flex items-center gap-2">
            <RepoAvatar remote={source.remote} name={source.repo} />
            <span className="font-medium">{source.repo}</span>
            <RemoteHost remote={source.remote} />
          </span>
          <span className="flex items-center gap-1.5">
            <GitBranchIcon className="size-4 text-muted-foreground" />
            {source.ref}
            <Badge variant="outline">{source.chosenBy}</Badge>
          </span>
          {checkout && (
            <span className="max-w-md truncate font-mono text-xs text-muted-foreground" title={checkout}>
              {checkout}
              {source.owned ? " (localspace's worktree)" : " (your checkout)"}
            </span>
          )}
          <span className="ml-auto">
            <RemoteLink remote={source.remote} />
          </span>
        </div>
        {unsaved.length > 0 && (
          <Alert className="mx-(--card-spacing) w-auto">
            <TriangleAlertIcon />
            <AlertTitle>Work not saved anywhere else</AlertTitle>
            <AlertDescription>
              <ul className="font-mono text-xs">
                {unsaved.map((u) => (
                  <li key={u}>{u}</li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        )}
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Commit</TableHead>
              <TableHead>Message</TableHead>
              <TableHead>Author</TableHead>
              <TableHead>When</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {paged.rows.map((cm) => (
              <TableRow
                key={cm.sha}
                className="cursor-pointer"
                onClick={() => {
                  setOpen(cm.sha)
                }}
              >
                <TableCell className="font-mono text-xs">
                  {cm.sha.slice(0, 7)}
                  {cm.sha === source.commit && (
                    <Badge variant="secondary" className="ml-2">
                      recorded
                    </Badge>
                  )}
                </TableCell>
                <TableCell className="max-w-lg truncate">{cm.subject}</TableCell>
                <TableCell className="text-muted-foreground">{cm.author}</TableCell>
                <TableCell className="text-muted-foreground tabular-nums">
                  <Since at={cm.at} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <Pager {...paged.pager} noun="commits" />
        <CommitDialog
          workspace={workspace}
          service={service}
          remote={source.remote}
          sha={open}
          onClose={() => {
            setOpen(undefined)
          }}
        />
      </div>
    </Skeleton>
  )
}
