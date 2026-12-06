import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { LockIcon, ServerIcon, SproutIcon, UsersIcon } from "lucide-react"

import * as c from "@/types/api"
import { Tag } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { AverageCell } from "@/features/templates/components/average-cell"
import { UnitTableHead } from "@/features/templates/components/unit-table-head"
import { UsedBy } from "@/features/templates/components/used-by"

/** TemplateResources lists a template's resources as the services table lists services: who uses each, its version, and how it is isolated. */
export function TemplateResources({ template: t }: { template: c.TemplateSummary }) {
  const paged = usePaged(t.resources)

  return (
    <>
      <Table className="table-fixed">
        <UnitTableHead name="Resource" source="Used by" detail="Version" usage={t.usage !== undefined} />
        <TableBody>
          {paged.rows.map((r) => (
            <TableRow key={r.name}>
              <TableCell>
                <UnitCell framework={r.kind} name={r.name} truncate />
              </TableCell>
              <TableCell>
                <UsedBy names={r.usedBy} services={t.services} />
              </TableCell>
              <TableCell className="text-muted-foreground tabular-nums">
                {r.version !== undefined && (
                  <span title={r.defaultVersion === true ? "The template names no version" : undefined}>
                    {r.version}
                    {r.defaultVersion === true && <span className="ml-1.5 text-xs">default</span>}
                  </span>
                )}
              </TableCell>
              {t.usage && (
                <>
                  <AverageCell usage={t.usage} unit={r.name} kind={c.UsageMemory} />
                  <AverageCell usage={t.usage} unit={r.name} kind={c.UsageVolume} />
                </>
              )}
              <TableCell>
                <ResourceTags resource={r} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="resources" />
    </>
  )
}

/**
 * ResourceTags say how a resource is isolated, in the services' tones: shared when only shared services use it,
 * "shared server" when new workspaces get a database on one, else shareable when its kind can be; then whether it is
 * seeded and has a read-only role.
 */
function ResourceTags({ resource: r }: { resource: c.TemplateResource }) {
  return (
    <div className="flex flex-wrap justify-end gap-1">
      {r.shared ? (
        <Tag tone="emerald">
          <UsersIcon />
          shared
        </Tag>
      ) : r.isolation === "database" ? (
        <Tag tone="emerald">
          <ServerIcon />
          shared server
        </Tag>
      ) : (
        r.shareable && (
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Tag tone="teal">
                  <UsersIcon />
                  shareable
                </Tag>
              </span>
            </TooltipTrigger>
            <TooltipContent>
              Each workspace gets its own; lo new --isolation {r.name}=database puts it on a shared server
            </TooltipContent>
          </Tooltip>
        )
      )}
      {r.seeded === true && (
        <Tag tone="violet">
          <SproutIcon />
          seeded
        </Tag>
      )}
      {r.readonlyRole === true && (
        <Tag tone="amber">
          <LockIcon />
          read-only role
        </Tag>
      )}
    </div>
  )
}
