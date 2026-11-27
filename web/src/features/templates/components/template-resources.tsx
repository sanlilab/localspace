import { LockIcon, ServerIcon, SproutIcon, UsersIcon } from "lucide-react"

import type * as c from "@/types/api"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { Tag } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { columns } from "@/features/templates/components/template-columns"

/** TemplateResources lists a template's resources as the services table lists services: who uses each, its version, and how it is isolated. */
export function TemplateResources({ template: t }: { template: c.TemplateSummary }) {
  return (
    <Table className="table-fixed">
      <TableHeader>
        <TableRow>
          <TableHead className={columns.name}>Resource</TableHead>
          <TableHead className={columns.source}>Used by</TableHead>
          <TableHead className={columns.detail}>Version</TableHead>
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
            <TableCell>
              <ResourceTags resource={r} />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** UsedBy lists the services that refer to a resource, each with its logo. */
function UsedBy({ names, services }: { names: string[]; services: c.TemplateService[] }) {
  if (names.length === 0) {
    return <span className="text-xs text-muted-foreground">no service</span>
  }

  return (
    <div className="flex flex-wrap gap-x-3 gap-y-1">
      {names.map((n) => {
        const s = services.find((x) => x.name === n)

        return (
          <span key={n} className="flex items-center gap-1.5 text-sm">
            <ServiceLogo framework={s?.framework} run={s?.run} className="size-4" />
            {n}
          </span>
        )
      })}
    </div>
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
