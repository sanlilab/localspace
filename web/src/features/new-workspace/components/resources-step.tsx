import { BoxIcon, FileCogIcon, ServerIcon } from "lucide-react"
import { Controller, type Control } from "react-hook-form"

import type * as c from "@/types/api"
import { FrameworkLogo, frameworkLabel } from "@/components/framework-logo"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { byTemplate, type Form } from "@/features/new-workspace/utils/form"

/** ResourcesStep decides where each resource keeps its data, as a table like the workspace's resources. */
export function ResourcesStep({ template, control }: { template: c.TemplateSummary; control: Control<Form> }) {
  if (template.resources.length === 0) {
    return <p className="text-sm text-muted-foreground">{template.name} has no resources.</p>
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Resource</TableHead>
          <TableHead>Isolation</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {template.resources.map((r) => (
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
                  <Select value={field.value ?? byTemplate} onValueChange={field.onChange}>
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
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
