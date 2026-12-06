import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { GitBranchIcon } from "lucide-react"

import { SetDialog } from "@/features/workspaces/components/set-dialog"
import type * as c from "@/types/api"
import { RepoAvatar } from "@/components/repo-avatar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"

export function SourcesTab({ workspace }: { workspace: c.Workspace }) {
  const paged = usePaged(workspace.sources)

  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Repo</TableHead>
            <TableHead>Ref</TableHead>
            <TableHead>Commit</TableHead>
            <TableHead>Checkout</TableHead>
            <TableHead>Services</TableHead>
            <TableHead className="w-0" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((s) => (
            <TableRow key={s.repo}>
              <TableCell>
                <span className="flex items-center gap-2.5">
                  <RepoAvatar remote={s.remote} name={s.repo} />
                  {s.remote?.url ? (
                    <a href={s.remote.url} target="_blank" rel="noreferrer" className="font-medium hover:underline">
                      {s.repo}
                    </a>
                  ) : (
                    <span className="font-medium">{s.repo}</span>
                  )}
                </span>
              </TableCell>
              <TableCell>
                <span className="flex items-center gap-2">
                  {s.ref}
                  <Badge variant="outline">{s.chosenBy}</Badge>
                </span>
              </TableCell>
              <TableCell className="font-mono text-xs">{s.commit.slice(0, 12)}</TableCell>
              <TableCell className="max-w-64 truncate text-muted-foreground" title={s.worktree ?? s.path}>
                {s.location}
                {s.owned ? ", owned" : ""} {s.worktree ?? s.path}
              </TableCell>
              <TableCell className="max-w-96 whitespace-normal">{s.services.join(", ")}</TableCell>
              <TableCell>
                <SetDialog
                  workspace={workspace}
                  source={s}
                  units={s.services}
                  title={`Switch ${s.repo}`}
                  description={`The workspace keeps its data; services running from ${s.repo} restart or rebuild on the new source. A service can also move to a remote, or back.`}
                  trigger={
                    <Button variant="ghost" size="sm">
                      <GitBranchIcon data-icon="inline-start" />
                      Switch
                    </Button>
                  }
                />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="repos" />
    </>
  )
}
