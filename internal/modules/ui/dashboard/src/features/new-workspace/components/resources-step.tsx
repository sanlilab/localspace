import { BoxIcon, FileCogIcon, ServerIcon } from "lucide-react"
import { Controller, useWatch, type Control } from "react-hook-form"

import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import type * as c from "@/types/api"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { UnitRemote } from "@/features/new-workspace/components/unit-remote"
import { byTemplate, runsHere, type Form } from "@/features/new-workspace/utils/form"

/** ResourcesStep decides where each resource keeps its data, as a table like the workspace's resources. */
export function ResourcesStep({ template, control }: { template: c.TemplateSummary; control: Control<Form> }) {
  const remote = useWatch({ control, name: "remote" })
  const paged = usePaged(template.resources)

  if (template.resources.length === 0) {
    return <p className="text-sm text-muted-foreground">{template.name} has no resources.</p>
  }

  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Resource</TableHead>
            <TableHead>Isolation</TableHead>
            <TableHead>Runs</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((r) => (
            <TableRow key={r.name} className="hover:bg-transparent">
              <TableCell>
                <div className="flex items-center gap-2.5">
                  <FrameworkLogo framework={r.kind} />
                  <div>
                    <label htmlFor={`isolation-${r.name}`} className="font-medium">
                      {r.name}
                    </label>
                    <div className="text-xs text-muted-foreground">{frameworkLabel(r.kind)}</div>
                  </div>
                </div>
              </TableCell>
              {/* Radix puts a hidden native select after the trigger; pinned to the top here, it no longer hangs below
                the last row and gives the table a scrollbar. */}
              <TableCell className="relative w-80 [&>select]:top-0">
                <Controller
                  control={control}
                  name={`isolation.${r.name}`}
                  render={({ field }) => (
                    <Select
                      value={field.value ?? byTemplate}
                      onValueChange={field.onChange}
                      disabled={!runsHere({ remote }, r.name, r.defaultRemote)}
                    >
                      <SelectTrigger id={`isolation-${r.name}`} className="w-72">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          <SelectItem value={byTemplate}>
                            <FileCogIcon />
                            As the template says
                          </SelectItem>
                          <SelectItem value="instance">
                            <BoxIcon />
                            Own instance
                          </SelectItem>
                          <SelectItem value="database">
                            <ServerIcon />
                            Database on a shared server
                          </SelectItem>
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  )}
                />
              </TableCell>
              <TableCell className="align-top">
                <UnitRemote control={control} unit={r} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="resources" />
    </>
  )
}
