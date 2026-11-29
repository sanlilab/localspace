import { GlobeIcon, UsersIcon } from "lucide-react"

import * as c from "@/types/api"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { ImageSource } from "@/components/image-source"
import { RepoSource } from "@/components/repo-source"
import { Tag } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { AverageCell } from "@/features/templates/components/average-cell"
import { columns } from "@/features/templates/components/template-columns"

/** TemplateServices lists a template's services: where their code comes from, their port, what they use on average, and what each offers. */
export function TemplateServices({ template: t }: { template: c.TemplateSummary }) {
  return (
    <Table className="table-fixed">
      <TableHeader>
        <TableRow>
          <TableHead className={columns.name}>Service</TableHead>
          <TableHead className={t.usage ? columns.sourceWithUsage : columns.source}>Source</TableHead>
          <TableHead className={columns.detail}>Port</TableHead>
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
        {t.services.map((s) => (
          <TableRow key={s.name}>
            <TableCell>
              <div className="flex items-center gap-2.5">
                <ServiceLogo framework={s.framework} run={s.run} />
                <div className="min-w-0">
                  <div className="truncate font-medium">{s.name}</div>
                  <div className="truncate text-xs text-muted-foreground">{frameworkLabel(s.framework, s.run)}</div>
                </div>
              </div>
            </TableCell>
            <TableCell>
              {s.image ? <ImageSource image={s.image} /> : <RepoSource repo={s.repo} remote={s.remote} />}
            </TableCell>
            <TableCell className="tabular-nums">{s.port === undefined ? "" : `:${String(s.port)}`}</TableCell>
            {t.usage && (
              <>
                <AverageCell usage={t.usage} unit={s.name} kind={c.UsageMemory} />
                <AverageCell usage={t.usage} unit={s.repo} kind={c.UsageWorktree} />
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
  )
}
