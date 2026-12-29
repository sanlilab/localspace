import { Link } from "@tanstack/react-router"

import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { NeededBy } from "@/components/needed-by.block"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { TableCell, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { UnitRemote } from "@/types/api"
import type { PartService } from "@/utils/profile-parts.types"

const columns: ColumnSpec<PartService>[] = [
  { id: "name", header: "Service", className: "w-[36%]", sort: { by: "name", value: (s) => s.service.name } },
  { id: "from", header: "Template", className: "w-[24%]", sort: { by: "name", value: (s) => s.template } },
  { id: "by", header: "Needed by", className: "w-[26%]", sort: { by: "number", value: (s) => s.by.length } },
  { id: "port", header: "Port", sort: { by: "number", value: (s) => s.service.port } },
]

const facets: FacetSpec<PartService>[] = [
  { id: "template", label: "Template", all: "All templates", value: (s) => s.template },
]

const search = { placeholder: "Search services", text: (s: PartService) => s.service.name }

/** ProfileServicesCard lists the services of a profile and those that they need. */
export function ProfileServicesCard({ services }: { services: PartService[] }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Services</CardTitle>
        <CardDescription>
          What the profile starts: the services that are in it, and the ones that those need.
        </CardDescription>
      </CardHeader>
      <CardContent className="card-flush">
        <DataTable
          data={services}
          columns={columns}
          search={search}
          facets={facets}
          rowId={(s) => `${s.template}/${s.service.name}`}
          defaultSort={{ id: "name", desc: false }}
          noun="services"
          renderRow={({ template, service: s, by }) => (
            <TableRow>
              <TableCell>
                <UnitCell
                  framework={s.framework}
                  run={s.run}
                  remote={
                    s.defaultRemote === undefined ? undefined : { name: s.defaultRemote, url: "", status: UnitRemote }
                  }
                  name={s.name}
                />
              </TableCell>
              <TableCell>
                <Link to="/templates/$name" params={{ name: template }} className="hover:underline">
                  {template}
                </Link>
              </TableCell>
              <TableCell>
                <NeededBy by={by} />
              </TableCell>
              <TableCell className="tabular-nums">{s.port === undefined ? "" : `:${String(s.port)}`}</TableCell>
            </TableRow>
          )}
        />
      </CardContent>
    </Card>
  )
}
