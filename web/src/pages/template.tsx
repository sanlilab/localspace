import { useQuery } from "@tanstack/react-query"
import { getRouteApi, Link } from "@tanstack/react-router"
import {
  ArrowLeftIcon,
  BoxesIcon,
  CircleCheckIcon,
  DatabaseIcon,
  FileWarningIcon,
  FolderGitIcon,
  GlobeIcon,
  LayoutTemplateIcon,
  PlusIcon,
  ServerIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react"
import { useState } from "react"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/api/client"
import { sampleReport, sampleTemplates } from "@/api/samples"
import type * as c from "@/api/contract"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { RepoAvatar } from "@/components/repo-avatar"
import { ImageSource } from "@/components/image-source"
import { WorkspaceTable } from "@/pages/workspaces"
import { Tag, toneClass, type Tone } from "@/components/tone-tag"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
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

const route = getRouteApi("/templates/$name")

/** TemplatePage is one template: what it runs, where its code comes from, and the workspaces made from it. */
export function TemplatePage() {
  const { name } = route.useParams()
  const templates = useQuery({ queryKey: keys.templates, queryFn: api.templates })
  const workspaces = useQuery({ queryKey: keys.workspaces, queryFn: api.workspaces })

  const found = templates.data?.find((t) => t.name === name)
  if (templates.data !== undefined && found === undefined) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No template {name}</EmptyTitle>
          <EmptyDescription>
            Templates live in the directories <code>templates</code> lists in config.yaml.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  const t = found ?? sampleTemplates[0]
  const users = (workspaces.data ?? []).filter((w) => w.template === t.name)

  return (
    <>
      <Link
        to="/templates"
        className="flex items-center gap-1.5 self-start text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeftIcon className="size-4" />
        Templates
      </Link>
      <Skeleton loading={found === undefined} label="Loading the template">
        <div className="flex flex-col gap-6">
          <TemplateHeader template={t} />
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <Count icon={ServerIcon} tone="sky" value={t.services.length} label="services" />
            <Count icon={DatabaseIcon} tone="violet" value={t.resources.length} label="resources" />
            <Count icon={FolderGitIcon} tone="amber" value={t.repos.length} label="repos" />
            <Count icon={BoxesIcon} tone="emerald" value={users.length} label="workspaces" />
          </div>
          <Card>
            <CardHeader>
              <CardTitle>Services</CardTitle>
              <CardDescription>
                What every workspace of {t.name} runs, each from its repo, on{" "}
                {t.defaultRef ? `${t.defaultRef} unless the workspace picks another branch` : "the branch it picks"}.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <TemplateServices template={t} />
            </CardContent>
          </Card>
          {t.resources.length > 0 && (
            <Card>
              <CardHeader>
                <CardTitle>Resources</CardTitle>
                <CardDescription>
                  What each workspace gets its own copy of, or a database on a shared server.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <TemplateResources template={t} />
              </CardContent>
            </Card>
          )}
          <TemplateUsers workspaces={users} />
        </div>
      </Skeleton>
    </>
  )
}

/** TemplateHeader is the template's name, whether it is valid, where it lives, and what to do with it. */
function TemplateHeader({ template: t }: { template: c.TemplateSummary }) {
  return (
    <div className="flex flex-wrap items-center gap-4">
      <span className="flex size-10 items-center justify-center rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400">
        <LayoutTemplateIcon className="size-5" />
      </span>
      <div className="flex min-w-0 flex-col gap-1">
        <div className="flex items-center gap-3">
          <h1 className="font-heading text-2xl font-semibold">{t.name}</h1>
          {t.problems === 0 && (
            <Tag tone="ok">
              <CircleCheckIcon />
              valid
            </Tag>
          )}
        </div>
        <p className="truncate text-sm text-muted-foreground" title={t.dir}>
          {t.dir}
        </p>
      </div>
      <div className="ml-auto">
        {t.problems > 0 ? (
          <ProblemsDialog template={t.name} count={t.problems} />
        ) : (
          <Button asChild>
            <Link to="/new" search={{ template: t.name }}>
              <PlusIcon data-icon="inline-start" />
              New workspace
            </Link>
          </Button>
        )}
      </div>
    </div>
  )
}

/** TemplateUsers lists the workspaces made from the template, as the workspaces page does. */
function TemplateUsers({ workspaces }: { workspaces: c.Workspace[] }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Workspaces</CardTitle>
        <CardDescription>Copies of the template on this machine, with what they use now.</CardDescription>
      </CardHeader>
      <CardContent>
        {workspaces.length === 0 ? (
          <p className="text-sm text-muted-foreground">None yet.</p>
        ) : (
          <WorkspaceTable workspaces={workspaces} />
        )}
      </CardContent>
    </Card>
  )
}

/** TemplateServices lists a template's services: their repo, what each runs as, and what it offers. */
function TemplateServices({ template: t }: { template: c.TemplateSummary }) {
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

/** TemplateResources lists a template's resources and their kinds. */
function TemplateResources({ template: t }: { template: c.TemplateSummary }) {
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
