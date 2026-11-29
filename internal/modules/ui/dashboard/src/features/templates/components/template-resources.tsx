import { LockIcon, ServerIcon, SproutIcon, UsersIcon } from "lucide-react"

import * as c from "@/types/api"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { UnitLogos } from "@/components/unit-logos"
import { Tag } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { AverageCell } from "@/features/templates/components/average-cell"
import { columns } from "@/features/templates/components/template-columns"

/** TemplateResources lists a template's resources as the services table lists services: who uses each, its version, and how it is isolated. */
export function TemplateResources({ template: t }: { template: c.TemplateSummary }) {
  return (
    <Table className="table-fixed">
      <TableHeader>
        <TableRow>
          <TableHead className={columns.name}>Resource</TableHead>
          <TableHead className={t.usage ? columns.sourceWithUsage : columns.source}>Used by</TableHead>
          <TableHead className={columns.detail}>Version</TableHead>
          {t.usage && (
            <>
              <TableHead className={columns.average}>Avg memory</TableHead>
              <TableHead className={columns.average}>Avg disk</TableHead>
            </>
          )}
          <TableHead />
        </TableRow>
      </TableHeader>
      <TableBody>
        {t.resources.map((r) => (
          <TableRow key={r.name}>
            <TableCell>
              <div className="flex items-center gap-2.5">
                <FrameworkLogo framework={r.kind} />
                <div className="min-w-0">
                  <div className="truncate font-medium">{r.name}</div>
                  <div className="truncate text-xs text-muted-foreground">{frameworkLabel(r.kind)}</div>
                </div>
              </div>
            </TableCell>
            <TableCell>
              <UsedBy names={r.usedBy} services={t.services} />
            </TableCell>
            <TableCell className="text-muted-foreground tabular-nums">
              {r.version === undefined ? "" : String(r.version)}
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
  )
}

/** UsedBy is the services that refer to a resource, in the same logo cell every table lists services with. */
function UsedBy({ names, services }: { names: string[]; services: c.TemplateService[] }) {
  if (names.length === 0) {
    return <span className="text-xs text-muted-foreground">no service</span>
  }

  return (
    <UnitLogos
      items={names.map((n) => {
        const s = services.find((x) => x.name === n)

        return { key: n, label: `${n} · ${frameworkLabel(s?.framework, s?.run)}`, framework: s?.framework, run: s?.run }
      })}
      count={names.length}
    />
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
