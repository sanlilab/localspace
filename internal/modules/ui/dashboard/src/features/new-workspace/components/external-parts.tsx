import { Controller, type Control } from "react-hook-form"

import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { ExternalChoice } from "@/components/external-choice"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import type { Form } from "@/features/new-workspace/utils/form"
import type * as c from "@/types/api"
import { autoChoice, hasSources } from "@/utils/remote-pick"

/**
 * ExternalParts is the form's choice of what each external part with sources reaches, of the templates in parts: the
 * order of its sources by default, or a workspace on this machine, a remote of the template, or a URL.
 */
export function ExternalParts({ parts, control }: { parts: c.TemplateSummary[]; control: Control<Form> }) {
  const externals = parts.flatMap((t) =>
    (t.external ?? []).filter((e) => hasSources(e)).map((external) => ({ template: t.name, external }))
  )
  const paged = usePaged(externals)

  if (externals.length === 0) {
    return null
  }

  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-sm font-medium">External</h3>
      <p className="text-sm text-muted-foreground">
        What the services use from outside the workspace. Auto tries the template&apos;s sources in order. A workspace
        already on this machine, a remote or a URL replaces that order for this workspace.
      </p>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Part</TableHead>
            {parts.length > 1 && <TableHead>Template</TableHead>}
            <TableHead>Reaches</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map(({ template, external: e }) => (
            <TableRow key={`${template}/${e.name}`} className="hover:bg-transparent">
              <TableCell className="pr-10 align-top">
                <label htmlFor={`external-${template}-${e.name}`} className="text-sm font-medium">
                  {e.name}
                </label>
                {e.service && <div className="text-xs text-muted-foreground">service {e.service}</div>}
              </TableCell>
              {parts.length > 1 && <TableCell className="align-top text-muted-foreground">{template}</TableCell>}
              <TableCell className="align-top">
                <Controller
                  control={control}
                  name={`external.${e.name}`}
                  render={({ field }) => (
                    <ExternalChoice
                      id={`external-${template}-${e.name}`}
                      part={e.name}
                      sources={e.sources ?? []}
                      value={field.value ?? autoChoice}
                      onChange={field.onChange}
                    />
                  )}
                />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="external parts" className="px-2" />
    </div>
  )
}
