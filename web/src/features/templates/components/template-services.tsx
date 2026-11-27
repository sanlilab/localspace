import { GlobeIcon, UsersIcon } from "lucide-react"

import type * as c from "@/types/api"
import { ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { ImageSource } from "@/components/image-source"
import { RepoAvatar } from "@/components/repo-avatar"
import { Tag } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"

/** TemplateServices lists a template's services: their repo, what each runs as, and what it offers. */
export function TemplateServices({ template: t }: { template: c.TemplateSummary }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Service</TableHead>
          <TableHead>Source</TableHead>
          <TableHead>Port</TableHead>
          <TableHead />
        </TableRow>
      </TableHeader>
      <TableBody>
        {t.services.map((s) => (
          <TableRow key={s.name}>
            <TableCell>
              <div className="flex items-center gap-2.5">
                <ServiceLogo framework={s.framework} run={s.run} />
                <div>
                  <div className="font-medium">{s.name}</div>
                  <div className="text-xs text-muted-foreground">{frameworkLabel(s.framework, s.run)}</div>
                </div>
              </div>
            </TableCell>
            <TableCell>
              {s.image ? (
                <ImageSource image={s.image} />
              ) : (
                <span className="flex items-center gap-2">
                  <RepoAvatar name={s.repo} />
                  {s.repo}
                </span>
              )}
            </TableCell>
            <TableCell className="tabular-nums">{s.port === undefined ? "" : `:${String(s.port)}`}</TableCell>
            <TableCell>
              <div className="flex justify-end gap-1">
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
