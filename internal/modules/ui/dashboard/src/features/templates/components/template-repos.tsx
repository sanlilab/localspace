import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import * as c from "@/types/api"
import { RepoSource } from "@/components/repo-source"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"
import { AverageCell } from "@/features/templates/components/average-cell"
import { UnitTableHead } from "@/features/templates/components/unit-table-head"
import { UsedBy } from "@/features/templates/components/used-by"

/**
 * TemplateRepos lists a template's repositories: the services that run from each and the average size of the
 * worktree a workspace gets of it, counted once however many services share it. Its columns line up with the
 * services' and resources' tables.
 */
export function TemplateRepos({ template: t }: { template: c.TemplateSummary }) {
  const paged = usePaged(t.repos)

  return (
    <>
      <Table className="table-fixed">
        <UnitTableHead name="Repo" source="Used by" detail="" usage={t.usage !== undefined} />
        <TableBody>
          {paged.rows.map((repo) => {
            const services = t.services.filter((s) => s.repo === repo)

            return (
              <TableRow key={repo}>
                <TableCell>
                  <RepoSource repo={repo} remote={services.find((s) => s.remote)?.remote} />
                </TableCell>
                <TableCell>
                  <UsedBy names={services.map((s) => s.name)} services={t.services} />
                </TableCell>
                <TableCell />
                {t.usage && (
                  <>
                    <TableCell />
                    <AverageCell usage={t.usage} unit={repo} kind={c.UsageWorktree} />
                  </>
                )}
                <TableCell />
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="repos" />
    </>
  )
}
