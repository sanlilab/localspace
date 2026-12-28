import { Link, useNavigate } from "@tanstack/react-router"
import { CircleCheckIcon, FileWarningIcon, LayoutTemplateIcon, PlusIcon } from "lucide-react"
import { Skeleton } from "skullet/react"

import { useTemplates } from "@/api/templates"
import { workspacesOf, useWorkspaces } from "@/api/workspaces"
import type * as c from "@/types/api"
import { DataTable, type ColumnSpec } from "@/components/data-table/data-table"
import { sampleTemplates } from "@/lib/samples"
import { frameworkLabel } from "@/components/framework-logo"
import { UnitLogos } from "@/components/unit-logos"
import { UsageTotals } from "@/features/templates/components/usage-totals"
import { Tag } from "@/components/tone-tag"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { EmptyState } from "@/components/empty-state"
import { TableCell, TableRow } from "@/components/ui/table"
import { stopRowClick } from "@/utils/rows"

/** TemplatesPage lists every template; a row opens its page. */
export function TemplatesPage() {
  const templates = useTemplates()
  const workspaces = useWorkspaces()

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
              <EmptyState title="No templates">Add a directory with a localspace.yaml to one of them.</EmptyState>
            ) : (
              <TemplateTable templates={list} workspaces={workspaces.data ?? []} />
            )
          }
        </Skeleton>
      </CardContent>
    </Card>
  )
}

interface TemplateRow {
  template: c.TemplateSummary
  /** workspaces is how many workspaces were made from the template. */
  workspaces: number
}

const columns: ColumnSpec<TemplateRow>[] = [
  { id: "name", header: "Template", className: "w-[28%]", sort: { by: "name", value: (r) => r.template.name } },
  {
    id: "services",
    header: "Services",
    className: "w-[20%]",
    sort: { by: "number", value: (r) => r.template.services.length },
  },
  {
    id: "resources",
    header: "Resources",
    className: "w-[20%]",
    sort: { by: "number", value: (r) => r.template.resources.length },
  },
  { id: "workspaces", header: "Workspaces", sort: { by: "number", value: (r) => r.workspaces } },
]
const averageColumn: ColumnSpec<TemplateRow> = {
  id: "average",
  header: "Average use",
  sort: { by: "number", value: (r) => r.template.usage?.memory },
}
// A template with problems is the one in trouble: of the valid ones none comes before another.
const statusColumn: ColumnSpec<TemplateRow> = {
  id: "status",
  header: "Status",
  sort: { by: "number", value: (r) => r.template.problems },
}

const withAverage = [...columns, averageColumn, statusColumn]
const withoutAverage = [...columns, statusColumn]

const search = { placeholder: "Search templates", text: (r: TemplateRow) => r.template.name }

function TemplateTable({ templates, workspaces }: { templates: c.TemplateSummary[]; workspaces: c.Workspace[] }) {
  const navigate = useNavigate()
  // The column shows only once some template has something recorded; with recording off none does.
  const usage = templates.some((t) => t.usage !== undefined)

  return (
    <DataTable
      data={templates.map((template) => ({ template, workspaces: workspacesOf(workspaces, template.name).length }))}
      columns={usage ? withAverage : withoutAverage}
      search={search}
      rowId={(r) => r.template.name}
      defaultSort={{ id: "name", desc: false }}
      noun="templates"
      actions
      renderRow={({ template: t, workspaces: count }) => (
        <TableRow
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
                <div className="max-w-64 truncate text-xs text-muted-foreground" title={t.dir}>
                  {t.dir}
                </div>
              </div>
            </div>
          </TableCell>
          <TableCell>
            <UnitLogos
              items={t.services.map((s) => ({
                key: s.name,
                label: `${s.name} · ${frameworkLabel(s.framework, s.run)}`,
                framework: s.framework,
                run: s.run,
              }))}
              count={t.services.length}
            />
          </TableCell>
          <TableCell>
            <UnitLogos
              items={t.resources.map((r) => ({
                key: r.name,
                label: `${r.name} · ${frameworkLabel(r.kind)}`,
                framework: r.kind,
              }))}
              count={t.resources.length}
            />
          </TableCell>
          <TableCell className="tabular-nums">{count}</TableCell>
          {usage && <TableCell>{t.usage && <UsageTotals usage={t.usage} className="flex-col gap-y-0.5" />}</TableCell>}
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
      )}
    />
  )
}
