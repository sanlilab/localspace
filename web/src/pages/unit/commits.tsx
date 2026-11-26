import { useQuery } from "@tanstack/react-query"
import { GitBranchIcon, TriangleAlertIcon } from "lucide-react"

import { api, keys } from "@/api/client"
import { RepoAvatar } from "@/components/repo-avatar"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { formatSince } from "@/lib/time"

/** CommitsTab is where a service's code comes from: its branch and checkout, unsaved work, and latest commits. */
export function CommitsTab({
  workspace,
  service,
}: {
  workspace: string
  service: string
}) {
  const history = useQuery({
    queryKey: keys.source(workspace, service),
    queryFn: () => api.source(workspace, service),
  })

  if (history.error) {
    return (
      <Alert variant="destructive">
        <AlertDescription>{history.error.message}</AlertDescription>
      </Alert>
    )
  }

  if (history.data === undefined) {
    return <Skeleton className="h-48" />
  }

  const { source, unsaved, commits } = history.data
  const checkout = source.path ?? source.worktree
  const commitURL = (sha: string) =>
    source.remote?.provider === "github"
      ? `${source.remote.url ?? ""}/commit/${sha}`
      : undefined

  return (
    <div className="flex flex-col gap-4">
      <Card size="sm">
        <CardContent className="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
          <span className="flex items-center gap-2">
            <RepoAvatar remote={source.remote} name={source.repo} />
            {source.remote?.url ? (
              <a
                href={source.remote.url}
                target="_blank"
                rel="noreferrer"
                className="font-medium hover:underline"
              >
                {source.remote.owner
                  ? `${source.remote.owner}/${source.remote.name}`
                  : source.repo}
              </a>
            ) : (
              <span className="font-medium">{source.repo}</span>
            )}
          </span>
          <span className="flex items-center gap-1.5">
            <GitBranchIcon className="size-4 text-muted-foreground" />
            {source.ref}
            <Badge variant="outline">{source.chosenBy}</Badge>
          </span>
          {checkout && (
            <span
              className="max-w-md truncate font-mono text-xs text-muted-foreground"
              title={checkout}
            >
              {checkout}
              {source.owned ? " (localspace's worktree)" : " (your checkout)"}
            </span>
          )}
        </CardContent>
      </Card>
      {unsaved.length > 0 && (
        <Alert>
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
          {commits.map((cm) => {
            const url = commitURL(cm.sha)

            return (
              <TableRow key={cm.sha}>
                <TableCell className="font-mono text-xs">
                  {url ? (
                    <a
                      href={url}
                      target="_blank"
                      rel="noreferrer"
                      className="hover:underline"
                    >
                      {cm.sha.slice(0, 7)}
                    </a>
                  ) : (
                    cm.sha.slice(0, 7)
                  )}
                  {cm.sha === source.commit && (
                    <Badge variant="secondary" className="ml-2">
                      recorded
                    </Badge>
                  )}
                </TableCell>
                <TableCell className="max-w-lg truncate">
                  {cm.subject}
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {cm.author}
                </TableCell>
                <TableCell
                  className="text-muted-foreground tabular-nums"
                  title={new Date(cm.at).toLocaleString()}
                >
                  {formatSince(cm.at)}
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}
