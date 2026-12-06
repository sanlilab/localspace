import { PlusIcon, XIcon } from "lucide-react"
import { Skeleton } from "skullet/react"
import { useState } from "react"

import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { useSettings } from "@/api/settings"
import { useTemplates } from "@/api/templates"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useSetDirs } from "@/features/settings/api/settings"
import { Section } from "@/features/settings/components/section"
import { sampleSettings } from "@/lib/samples"
import { toasts } from "@/lib/toasts"
import type * as c from "@/types/api"

/**
 * DirsSection is where localspace clones the repos that templates give by URL and makes the worktrees of workspaces,
 * for every template and for one template.
 */
export function DirsSection() {
  const settings = useSettings()

  return (
    <Section
      title="Directories"
      description="Where localspace clones the repos that a template gives by URL, and where it makes the worktrees of workspaces. A change applies to the clones and worktrees made after it: workspaces keep the ones they have."
    >
      <Skeleton data={settings.data} sample={sampleSettings} label="Loading the settings">
        {(s) => <DirsForm key={JSON.stringify(s.dirs)} dirs={s.dirs} />}
      </Skeleton>
    </Section>
  )
}

/** Row is one template's directories; an empty one falls back to the directory of every template. */
interface Row {
  template: string
  repos: string
  worktrees: string
}

function rowsOf(templates: c.DirsConfig["templates"]): Row[] {
  return Object.entries(templates)
    .map(([template, d]) => ({ template, repos: d.repos, worktrees: d.worktrees }))
    .toSorted((a, b) => a.template.localeCompare(b.template))
}

function DirsForm({ dirs }: { dirs: c.DirsConfig }) {
  const set = useSetDirs()
  const [repos, setRepos] = useState(dirs.repos)
  const [worktrees, setWorktrees] = useState(dirs.worktrees)
  const [rows, setRows] = useState(() => rowsOf(dirs.templates))
  const paged = usePaged(rows)

  const value: c.DirsConfig = {
    repos,
    worktrees,
    templates: Object.fromEntries(rows.map((r) => [r.template, { repos: r.repos, worktrees: r.worktrees }])),
  }
  const changed =
    repos !== dirs.repos ||
    worktrees !== dirs.worktrees ||
    JSON.stringify(rows) !== JSON.stringify(rowsOf(dirs.templates))

  const change = (template: string, part: Partial<Row> | null) => {
    setRows(
      part === null
        ? rows.filter((r) => r.template !== template)
        : rows.map((r) => (r.template === template ? { ...r, ...part } : r))
    )
  }

  return (
    <FieldGroup>
      <Field>
        <FieldLabel htmlFor="dirs-repos">Clones</FieldLabel>
        <Input
          id="dirs-repos"
          className="max-w-xl font-mono"
          placeholder={dirs.defaultRepos}
          value={repos}
          onChange={(e) => {
            setRepos(e.target.value)
          }}
        />
        <FieldDescription>
          A repo with a url and no path is cloned here, into a directory with the name of its repository. Empty uses the
          directory shown.
        </FieldDescription>
      </Field>
      <Field>
        <FieldLabel htmlFor="dirs-worktrees">Worktrees</FieldLabel>
        <Input
          id="dirs-worktrees"
          className="max-w-xl font-mono"
          placeholder={dirs.defaultWorktrees}
          value={worktrees}
          onChange={(e) => {
            setWorktrees(e.target.value)
          }}
        />
        <FieldDescription>
          The worktrees of a workspace go into a directory with its name. Empty uses the directory shown.
        </FieldDescription>
      </Field>
      <FieldSet>
        <FieldLegend variant="label">For one template</FieldLegend>
        <FieldDescription>
          These directories replace the ones above for the workspaces of the template.
        </FieldDescription>
        <TemplateRows
          rows={paged.rows}
          fallback={{ repos: repos || dirs.defaultRepos, worktrees: worktrees || dirs.defaultWorktrees }}
          onChange={change}
        />
        <Pager {...paged.pager} noun="templates" className="px-2" />
        <AddTemplate
          taken={rows.map((r) => r.template)}
          onAdd={(template) => {
            const next = rowsOf({ ...value.templates, [template]: { repos: "", worktrees: "" } })
            setRows(next)
            // The new row is in name order: show the page it is on.
            paged.pager.onPage(Math.floor(next.findIndex((r) => r.template === template) / paged.pager.paging.size) + 1)
          }}
        />
      </FieldSet>
      <div>
        <Button
          disabled={set.isPending || !changed}
          onClick={() => {
            set.mutate(value, toasts("Directories saved"))
          }}
        >
          Save
        </Button>
      </div>
    </FieldGroup>
  )
}

/**
 * TemplateRows are the templates with directories of their own, each with the directories it falls back to as
 * placeholders. onChange changes a template's directories, or removes the template with null.
 */
function TemplateRows({
  rows,
  fallback,
  onChange,
}: {
  rows: Row[]
  fallback: { repos?: string; worktrees?: string }
  onChange: (template: string, part: Partial<Row> | null) => void
}) {
  if (rows.length === 0) {
    return null
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Template</TableHead>
          <TableHead>Clones</TableHead>
          <TableHead>Worktrees</TableHead>
          <TableHead />
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.template}>
            <TableCell className="font-mono">{r.template}</TableCell>
            <TableCell>
              <Input
                aria-label={`Clones of ${r.template}`}
                className="font-mono"
                placeholder={fallback.repos}
                value={r.repos}
                onChange={(e) => {
                  onChange(r.template, { repos: e.target.value })
                }}
              />
            </TableCell>
            <TableCell>
              <Input
                aria-label={`Worktrees of ${r.template}`}
                className="font-mono"
                placeholder={fallback.worktrees}
                value={r.worktrees}
                onChange={(e) => {
                  onChange(r.template, { worktrees: e.target.value })
                }}
              />
            </TableCell>
            <TableCell className="text-right">
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Remove ${r.template}`}
                onClick={() => {
                  onChange(r.template, null)
                }}
              >
                <XIcon className="text-red-600" />
              </Button>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** AddTemplate picks a template that has no directories of its own yet. */
function AddTemplate({ taken, onAdd }: { taken: string[]; onAdd: (template: string) => void }) {
  const templates = useTemplates()
  const [picked, setPicked] = useState("")
  const free = (templates.data ?? []).map((t) => t.name).filter((n) => !taken.includes(n))

  if (free.length === 0) {
    return null
  }

  return (
    <div className="flex gap-2">
      <Select value={picked} onValueChange={setPicked}>
        <SelectTrigger aria-label="Template" className="w-60">
          <SelectValue placeholder="Template" />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            {free.map((n) => (
              <SelectItem key={n} value={n}>
                {n}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
      <Button
        variant="outline"
        disabled={picked === ""}
        onClick={() => {
          onAdd(picked)
          setPicked("")
        }}
      >
        <PlusIcon data-icon="inline-start" />
        Add
      </Button>
    </div>
  )
}
