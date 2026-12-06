import { FileWarningIcon } from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import type * as c from "@/types/api"
import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { useTemplateReport } from "@/features/templates/api/validate-template"
import { sampleReport } from "@/lib/samples"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"

/** ProblemsDialog is `lo template validate`: what keeps the template from being used. */
export function ProblemsDialog({ template, count }: { template: string; count: number }) {
  const [open, setOpen] = useState(false)
  const report = useTemplateReport(template, open)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="destructive">
          <FileWarningIcon data-icon="inline-start" />
          {count} {count === 1 ? "problem" : "problems"}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Problems in {template}</DialogTitle>
          <DialogDescription>{report.data?.file}</DialogDescription>
        </DialogHeader>
        <Skeleton data={report.data} sample={sampleReport} label="Loading the problems">
          {(r) => <Problems problems={r.problems} />}
        </Skeleton>
      </DialogContent>
    </Dialog>
  )
}

/** Problems lists the problems of a template, a page at a time. */
function Problems({ problems }: { problems: c.Problem[] }) {
  const paged = usePaged(problems)

  return (
    <div className="flex min-w-0 flex-col gap-3">
      <Table>
        <TableBody>
          {paged.rows.map((p) => (
            <TableRow key={`${p.file ?? ""}:${String(p.line)}:${String(p.column ?? 0)}:${p.message}`}>
              <TableCell className="font-mono text-xs tabular-nums">
                {p.line}
                {p.column !== undefined && `:${String(p.column)}`}
              </TableCell>
              <TableCell className="font-mono text-xs">
                {p.file !== undefined && <div className="text-muted-foreground">{p.file}</div>}
                {p.path}
              </TableCell>
              <TableCell className="whitespace-normal">{p.message}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="problems" className="px-2" />
    </div>
  )
}
