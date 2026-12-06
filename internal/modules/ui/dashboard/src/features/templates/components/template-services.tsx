import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { GlobeIcon, UsersIcon } from "lucide-react"

import * as c from "@/types/api"
import { ImageSource } from "@/components/image-source"
import { RepoSource } from "@/components/repo-source"
import { Tag } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { AverageCell } from "@/features/templates/components/average-cell"
import { UnitTableHead } from "@/features/templates/components/unit-table-head"

/** TemplateServices lists a template's services: where their code comes from, their port, what they use on average, and what each offers. */
export function TemplateServices({ template: t }: { template: c.TemplateSummary }) {
  const paged = usePaged(t.services)

  return (
    <>
      <Table className="table-fixed">
        <UnitTableHead name="Service" source="Source" detail="Port" usage={t.usage !== undefined} />
        <TableBody>
          {paged.rows.map((s) => (
            <TableRow key={s.name}>
              <TableCell>
                <UnitCell framework={s.framework} run={s.run} name={s.name} truncate />
              </TableCell>
              <TableCell>
                {s.image ? <ImageSource image={s.image} /> : <RepoSource repo={s.repo} remote={s.remote} />}
              </TableCell>
              <TableCell className="tabular-nums">{s.port === undefined ? "" : `:${String(s.port)}`}</TableCell>
              {t.usage && (
                <>
                  <AverageCell usage={t.usage} unit={s.name} kind={c.UsageMemory} />
                  {/* A worktree is a repo's, and several services can run from one: the repos table holds its size. */}
                  <TableCell />
                </>
              )}
              <TableCell>
                <div className="flex flex-wrap justify-end gap-1">
                  {s.expose && (
                    <Tag tone="sky">
                      <GlobeIcon />
                      public URL
                    </Tag>
                  )}
                  {s.shared ? (
                    <Tag tone="emerald">
                      <UsersIcon />
                      shared
                    </Tag>
                  ) : (
                    s.shareable && (
                      <Tag tone="teal">
                        <UsersIcon />
                        shareable
                      </Tag>
                    )
                  )}
                </div>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="services" />
    </>
  )
}
