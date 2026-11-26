import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { FileWarningIcon, PlusIcon } from "lucide-react"
import { useState } from "react"

import { api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { Badge } from "@/components/ui/badge"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"

export function TemplatesPage() {
  const templates = useQuery({
    queryKey: keys.templates,
    queryFn: api.templates,
  })

  if (templates.data === undefined) {
    return <Skeleton className="h-48" />
  }

  if (templates.data.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No templates</EmptyTitle>
          <EmptyDescription>
            Templates live in the directories <code>templates</code> lists in
            config.yaml.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <div className="grid gap-6 md:grid-cols-2">
      {templates.data.map((t) => (
        <TemplateCard key={t.name} template={t} />
      ))}
    </div>
  )
}

function TemplateCard({ template: t }: { template: c.TemplateSummary }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.name}</CardTitle>
        <CardDescription className="truncate" title={t.dir}>
          {t.dir}
        </CardDescription>
        <CardAction>
          {t.problems > 0 ? (
            <ProblemsDialog template={t.name} count={t.problems} />
          ) : (
            <Button size="sm" variant="outline" asChild>
              <Link to="/new" search={{ template: t.name }}>
                <PlusIcon data-icon="inline-start" />
                Workspace
              </Link>
            </Button>
          )}
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-col gap-4 text-sm">
        <div className="flex flex-wrap gap-2">
          {t.repos.map((r) => (
            <Badge key={r} variant="secondary">
              {r}
            </Badge>
          ))}
          {t.defaultRef && (
            <span className="text-muted-foreground">
              default ref {t.defaultRef}
            </span>
          )}
        </div>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Service</TableHead>
              <TableHead>Runs as</TableHead>
              <TableHead>Port</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {t.services.map((s) => (
              <TableRow key={s.name}>
                <TableCell>
                  <span className="flex items-center gap-2 font-medium">
                    <FrameworkLogo
                      framework={s.framework}
                      run={s.run}
                      className="size-4"
                    />
                    {s.name}
                  </span>
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {s.framework
                    ? `${frameworkLabel(s.framework)} ${s.run}`
                    : s.run}
                  {s.repo && ` from ${s.repo}`}
                </TableCell>
                <TableCell className="tabular-nums">{s.port}</TableCell>
                <TableCell className="flex gap-1">
                  {s.expose && <Badge variant="outline">public URL</Badge>}
                  {s.shared && <Badge variant="outline">shared</Badge>}
                </TableCell>
              </TableRow>
            ))}
            {t.resources.map((r) => (
              <TableRow key={r.name}>
                <TableCell>
                  <span className="flex items-center gap-2 font-medium">
                    <FrameworkLogo framework={r.kind} className="size-4" />
                    {r.name}
                  </span>
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {r.kind} resource
                </TableCell>
                <TableCell />
                <TableCell />
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}

/** ProblemsDialog is `lo template validate`: what keeps the template from being used. */
function ProblemsDialog({
  template,
  count,
}: {
  template: string
  count: number
}) {
  const [open, setOpen] = useState(false)
  const report = useQuery({
    queryKey: [...keys.templates, template, "validate"],
    queryFn: () => api.validate(template),
    enabled: open,
  })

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
        {report.data === undefined ? (
          <Skeleton className="h-24" />
        ) : (
          <Table>
            <TableBody>
              {report.data.problems.map((p) => (
                <TableRow
                  key={`${String(p.line)}:${String(p.column ?? 0)}:${p.message}`}
                >
                  <TableCell className="font-mono text-xs tabular-nums">
                    {p.line}
                    {p.column !== undefined && `:${String(p.column)}`}
                  </TableCell>
                  <TableCell className="font-mono text-xs">{p.path}</TableCell>
                  <TableCell className="whitespace-normal">
                    {p.message}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </DialogContent>
    </Dialog>
  )
}
