import { TriangleAlertIcon } from "lucide-react"
import { Controller, useWatch, type Control } from "react-hook-form"
import { Skeleton } from "skullet/react"

import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { RepoAvatar } from "@/components/repo-avatar"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { FieldError } from "@/components/ui/field"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { BranchPicker } from "@/features/new-workspace/components/branch-picker"
import type { Form } from "@/features/new-workspace/utils/form"
import { withoutMatch } from "@/features/new-workspace/utils/without-match.util"
import type * as c from "@/types/api"

interface SourcesProps {
  /** parts are the templates with only what each workspace gets. */
  parts: c.TemplateSummary[]
  branches: c.RepoBranches[]
  /** loading is true until the branches arrive; the pickers and avatars that need them show skeletons meanwhile. */
  loading: boolean
  control: Control<Form>
}

/** Sources is a row for each repository of the workspaces: the branch their services run from. */
export function Sources({ parts, branches, loading, control }: SourcesProps) {
  // Templates can share a repository, which then has one branch for all of them.
  const repos = [...new Set(parts.flatMap((t) => t.repos))]
  const paged = usePaged(repos)
  const [match, picks] = useWatch({ control, name: ["match", "picks"] })
  // A picked branch does not follow the word.
  const missing = withoutMatch(
    match.trim(),
    branches.filter((b) => repos.includes(b.repo) && (picks[b.repo] ?? "") === "")
  )

  return (
    <>
      {!loading && missing !== null && (
        <Alert>
          <TriangleAlertIcon />
          <AlertDescription>{missing}</AlertDescription>
        </Alert>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Repo</TableHead>
            <TableHead>Branch</TableHead>
            <TableHead>Services</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((name) => {
            const repo = branches.find((b) => b.repo === name)
            const users = parts.filter((t) => t.repos.includes(name))

            return (
              <TableRow key={name} className="hover:bg-transparent">
                <TableCell>
                  <label htmlFor={`pick-${name}`} className="flex items-center gap-2">
                    <Skeleton loading={loading} label={`Loading ${name}`}>
                      <RepoAvatar remote={repo?.remote} name={name} />
                    </Skeleton>
                    <span className="text-sm font-medium">{name}</span>
                  </label>
                </TableCell>
                <TableCell className="w-80">
                  <Skeleton loading={loading} label={`Loading the branches of ${name}`}>
                    <Controller
                      control={control}
                      name={`picks.${name}`}
                      render={({ field }) => (
                        <BranchPicker
                          id={`pick-${name}`}
                          value={field.value ?? ""}
                          onChange={field.onChange}
                          branches={repo?.branches ?? []}
                          fallback={repo === undefined || repo.default === "" ? users[0].defaultRef : repo.default}
                          matched={repo?.matched ?? false}
                        />
                      )}
                    />
                  </Skeleton>
                  {repo?.problem && <FieldError>{repo.problem}</FieldError>}
                </TableCell>
                <TableCell className="text-muted-foreground tabular-nums">
                  {users.flatMap((t) => t.services).filter((s) => s.repo === name).length}
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="repos" className="px-2" />
    </>
  )
}
