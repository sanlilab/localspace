import type * as c from "@/types/api"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"

/** TemplateResources lists a template's resources and their kinds. */
export function TemplateResources({ template: t }: { template: c.TemplateSummary }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Resource</TableHead>
          <TableHead>Kind</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {t.resources.map((r) => (
          <TableRow key={r.name}>
            <TableCell>
              <span className="flex items-center gap-2.5 font-medium">
                <FrameworkLogo framework={r.kind} />
                {r.name}
              </span>
            </TableCell>
            <TableCell className="text-muted-foreground">{frameworkLabel(r.kind)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
