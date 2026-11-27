import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { CircleCheckIcon, FileWarningIcon, LayoutTemplateIcon, PlusIcon } from "lucide-react"
import { Skeleton } from "skullet/react"

import { api, keys } from "@/lib/api-client"
import type * as c from "@/types/api"
import { sampleTemplates } from "@/lib/samples"
import { FrameworkLogo, ServiceLogo, frameworkLabel } from "@/components/framework-logo"
import { Tag } from "@/components/tone-tag"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { stopRowClick } from "@/utils/rows"

/** TemplatesPage lists every template; a row opens its page. */
export function TemplatesPage() {
  const templates = useQuery({ queryKey: keys.templates, queryFn: api.templates })
  const workspaces = useQuery({ queryKey: keys.workspaces, queryFn: api.workspaces })

  return (
    <Card>
      <CardHeader>
        <CardTitle>Templates</CardTitle>
        <CardDescription>
          The systems a workspace can copy, from the directories <code>templates</code> lists in config.yaml.
        </CardDescription>
      </CardHeader>
      <CardContent className="card-flush">
        <Skeleton data={templates.data} sample={sampleTemplates} label="Loading templates">
          {(list) =>
            list.length === 0 ? (
              <Empty>
                <EmptyHeader>
                  <EmptyTitle>No templates</EmptyTitle>
                  <EmptyDescription>Add a directory with a localspace.yaml to one of them.</EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <TemplateTable templates={list} workspaces={workspaces.data ?? []} />
            )
          }
        </Skeleton>
      </CardContent>
    </Card>
  )
}

function TemplateTable({ templates, workspaces }: { templates: c.TemplateSummary[]; workspaces: c.Workspace[] }) {
  const navigate = useNavigate()

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Template</TableHead>
          <TableHead>Services</TableHead>
          <TableHead>Resources</TableHead>
          <TableHead>Workspaces</TableHead>
          <TableHead>Status</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {templates.map((t) => (
          <TableRow
            key={t.name}
            className="cursor-pointer"
            onClick={() => {
              void navigate({ to: "/templates/$name", params: { name: t.name } })
            }}
          >
            <TableCell>
              <div className="flex items-center gap-2.5">
                <span className="flex size-8 items-center justify-center rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400">
                  <LayoutTemplateIcon className="size-4" />
                </span>
                <div className="min-w-0">
                  <Link to="/templates/$name" params={{ name: t.name }} className="font-medium hover:underline">
                    {t.name}
                  </Link>
                  <div className="max-w-80 truncate text-xs text-muted-foreground" title={t.dir}>
                    {t.dir}
                  </div>
                </div>
              </div>
            </TableCell>
            <TableCell>
              <Logos
                items={t.services.map((s) => ({
                  key: s.name,
                  label: `${s.name} · ${frameworkLabel(s.framework, s.run)}`,
                  logo: <ServiceLogo framework={s.framework} run={s.run} />,
                }))}
              />
            </TableCell>
            <TableCell>
              <Logos
                items={t.resources.map((r) => ({
                  key: r.name,
                  label: `${r.name} · ${frameworkLabel(r.kind)}`,
                  logo: <FrameworkLogo framework={r.kind} />,
                }))}
              />
            </TableCell>
            <TableCell className="tabular-nums">{workspaces.filter((w) => w.template === t.name).length}</TableCell>
            <TableCell>
              {t.problems === 0 ? (
                <Tag tone="ok">
                  <CircleCheckIcon />
                  valid
                </Tag>
              ) : (
                <Tag tone="bad">
                  <FileWarningIcon />
                  {t.problems} {t.problems === 1 ? "problem" : "problems"}
                </Tag>
              )}
            </TableCell>
            <TableCell onClick={stopRowClick}>
              {t.problems === 0 && (
                <Button size="sm" variant="outline" asChild>
                  <Link to="/new" search={{ template: t.name }}>
                    <PlusIcon data-icon="inline-start" className="text-emerald-600" />
                    Workspace
                  </Link>
                </Button>
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** Logos is a row of logos, each naming itself in a tooltip, and how many there are. */
function Logos({ items }: { items: { key: string; label: string; logo: React.ReactNode }[] }) {
  return (
    <div className="flex items-center gap-1.5">
      {items.map((i) => (
        <Tooltip key={i.key}>
          <TooltipTrigger asChild>
            <span>{i.logo}</span>
          </TooltipTrigger>
          <TooltipContent>{i.label}</TooltipContent>
        </Tooltip>
      ))}
      <span className="text-xs text-muted-foreground tabular-nums">{items.length}</span>
    </div>
  )
}
