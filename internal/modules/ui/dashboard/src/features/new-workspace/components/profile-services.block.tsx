import type { Control } from "react-hook-form"

import { NeededBy } from "@/components/needed-by.block"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { Runs } from "@/features/new-workspace/components/runs.block"
import { ServiceList } from "@/features/new-workspace/components/service-list.block"
import type { Form } from "@/features/new-workspace/utils/form"
import type { PartService } from "@/utils/profile-parts.types"

interface ProfileServicesProps {
  services: PartService[]
  templates: string[]
  control: Control<Form>
}

/** ProfileServices is a row for each service that the profile brings, with why it comes and where it runs. */
export function ProfileServices({ services, templates, control }: ProfileServicesProps) {
  return (
    <ServiceList
      services={services}
      nameOf={(s) => s.service.name}
      facet={{
        id: "template",
        label: "Template",
        all: "All templates",
        options: templates,
        value: (s) => s.template,
      }}
    >
      {(rows) => (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Service</TableHead>
              <TableHead>Template</TableHead>
              <TableHead>Needed by</TableHead>
              <TableHead>Runs</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map(({ template, service: s, by }) => (
              <TableRow key={`${template}/${s.name}`} className="hover:bg-transparent">
                <TableCell className="align-top">
                  <UnitCell framework={s.framework} run={s.run} name={s.name} />
                </TableCell>
                <TableCell className="align-top text-muted-foreground">{template}</TableCell>
                <TableCell className="align-top">
                  <NeededBy by={by} />
                </TableCell>
                <TableCell className="align-top">
                  <Runs service={s} control={control} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </ServiceList>
  )
}
