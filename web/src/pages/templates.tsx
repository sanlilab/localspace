import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import {
  BoxesIcon,
  CircleCheckIcon,
  DatabaseIcon,
  FileWarningIcon,
  FolderGitIcon,
  GitBranchIcon,
  GlobeIcon,
  LayoutTemplateIcon,
  PlusIcon,
  ServerIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react"
import { useState, type ReactNode } from "react"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/api/client"
import { sampleReport, sampleTemplates } from "@/api/samples"
import type * as c from "@/api/contract"
import { Badge } from "@/components/ui/badge"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { Button } from "@/components/ui/button"
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { cn } from "@/lib/utils"

export function TemplatesPage() {
  const templates = useQuery({
    queryKey: keys.templates,
    queryFn: api.templates,
  })
  const workspaces = useQuery({ queryKey: keys.workspaces, queryFn: api.workspaces })

  const loading = templates.data === undefined
  const list = templates.data ?? sampleTemplates

  if (list.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No templates</EmptyTitle>
          <EmptyDescription>
            Templates live in the directories <code>templates</code> lists in config.yaml.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  return (
    <Skeleton loading={loading} label="Loading templates">
      <div className="grid gap-6 md:grid-cols-2">
        {list.map((t) => (
          <TemplateCard
            key={t.name}
            template={t}
            inUse={(workspaces.data ?? []).filter((w) => w.template === t.name).length}
          />
        ))}
      </div>
    </Skeleton>
  )
}

interface TemplateCardProps {
  template: c.TemplateSummary
  /** inUse is how many workspaces are copies of the template. */
  inUse: number
}

function TemplateCard({ template: t, inUse }: TemplateCardProps) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2.5">
          <span className="flex size-8 items-center justify-center rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400">
            <LayoutTemplateIcon className="size-4" />
          </span>
          {t.name}
          {t.problems === 0 && (
            <Tag tone="ok">
              <CircleCheckIcon />
              valid
            </Tag>
          )}
        </CardTitle>
        <CardDescription className="truncate" title={t.dir}>
          {t.dir}
        </CardDescription>
        <CardAction>
          {t.problems > 0 ? (
            <ProblemsDialog template={t.name} count={t.problems} />
          ) : (
            <Button size="sm" variant="outline" asChild>
              <Link to="/new" search={{ template: t.name }}>
                <PlusIcon data-icon="inline-start" className="text-emerald-600" />
                Workspace
              </Link>
            </Button>
          )}
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-col gap-4 text-sm">
        <div className="grid grid-cols-4 gap-2">
          <Count icon={ServerIcon} tone="sky" value={t.services.length} label="services" />
          <Count icon={DatabaseIcon} tone="violet" value={t.resources.length} label="resources" />
          <Count icon={FolderGitIcon} tone="amber" value={t.repos.length} label="repos" />
          <Count icon={BoxesIcon} tone="emerald" value={inUse} label="workspaces" />
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {t.repos.map((r) => (
            <span key={r} className="flex items-center gap-1.5 rounded-md border px-1.5 py-1 text-xs">
              <RepoAvatar name={r} className="size-4 rounded" />
              {r}
            </span>
          ))}
          {t.defaultRef && (
            <span className="flex items-center gap-1 text-xs text-muted-foreground">
              <GitBranchIcon className="size-3.5" />
              {t.defaultRef} by default
            </span>
          )}
        </div>
        <TemplateUnits template={t} />
      </CardContent>
    </Card>
  )
}

/** TemplateUnits lists a template's services and resources with what each runs as and what it offers. */
function TemplateUnits({ template: t }: { template: c.TemplateSummary }) {
  return (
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
                <ServiceLogo framework={s.framework} run={s.run} className="size-4" />
                {s.name}
              </span>
            </TableCell>
            <TableCell className="text-muted-foreground">{frameworkLabel(s.framework, s.run)}</TableCell>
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
        {t.resources.map((r) => (
          <TableRow key={r.name}>
            <TableCell>
              <span className="flex items-center gap-2 font-medium">
                <FrameworkLogo framework={r.kind} className="size-4" />
                {r.name}
              </span>
            </TableCell>
            <TableCell className="text-muted-foreground">{frameworkLabel(r.kind)} resource</TableCell>
            <TableCell />
            <TableCell />
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

type Tone = "ok" | "sky" | "violet" | "amber" | "emerald" | "teal"

const toneClass: Record<Tone, string> = {
  ok: "border-emerald-600/30 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-400",
  sky: "border-sky-600/30 bg-sky-50 text-sky-700 dark:bg-sky-950/40 dark:text-sky-400",
  violet: "border-violet-600/30 bg-violet-50 text-violet-700 dark:bg-violet-950/40 dark:text-violet-400",
  amber: "border-amber-600/30 bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-400",
  emerald: "border-emerald-600/30 bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-400",
  teal: "border-teal-600/30 bg-teal-50 text-teal-700 dark:bg-teal-950/40 dark:text-teal-400",
}

/** Tag is a small badge in a tone, for what a service or template offers. */
function Tag({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <Badge variant="outline" className={toneClass[tone]}>
      {children}
    </Badge>
  )
}

interface CountProps {
  icon: LucideIcon
  tone: Exclude<Tone, "ok">
  value: number
  label: string
}

/** Count is one of a template's totals, in a tinted tile with its icon. */
function Count({ icon: Icon, tone, value, label }: CountProps) {
  return (
    <div className={cn("flex items-center gap-2 rounded-lg border px-2.5 py-2", toneClass[tone])}>
      <Icon className="size-4 shrink-0" />
      <div className="flex flex-col leading-tight">
        <span className="text-base font-semibold tabular-nums">{value}</span>
        <span className="text-xs opacity-80">{label}</span>
      </div>
    </div>
  )
}

/** ProblemsDialog is `lo template validate`: what keeps the template from being used. */
function ProblemsDialog({ template, count }: { template: string; count: number }) {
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
        <Skeleton data={report.data} sample={sampleReport} label="Loading the problems">
          {(r) => (
            <Table>
              <TableBody>
                {r.problems.map((p) => (
                  <TableRow key={`${String(p.line)}:${String(p.column ?? 0)}:${p.message}`}>
                    <TableCell className="font-mono text-xs tabular-nums">
                      {p.line}
                      {p.column !== undefined && `:${String(p.column)}`}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{p.path}</TableCell>
                    <TableCell className="whitespace-normal">{p.message}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Skeleton>
      </DialogContent>
    </Dialog>
  )
}
