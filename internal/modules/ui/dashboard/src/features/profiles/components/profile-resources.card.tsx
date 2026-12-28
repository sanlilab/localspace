import { Link } from "@tanstack/react-router"

import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { UnitCell } from "@/components/unit-cell"
import { UsedBy } from "@/components/used-by"
import type { PartResource, PartService } from "@/utils/profile-parts.types"

/** ProfileResourcesCard lists the resources that the services of a profile use, in columns as wide as the services'. */
export function ProfileResourcesCard({ resources, services }: { resources: PartResource[]; services: PartService[] }) {
  const paged = usePaged(resources)

  return (
    <Card>
      <CardHeader>
        <CardTitle>Resources</CardTitle>
        <CardDescription>What the services above use.</CardDescription>
      </CardHeader>
      <CardContent className="card-flush">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[36%]">Resource</TableHead>
              <TableHead className="w-[24%]">Template</TableHead>
              <TableHead className="w-[26%]">Used by</TableHead>
              <TableHead>Version</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {paged.rows.map(({ template, resource: r, by }) => (
              <TableRow key={`${template}/${r.name}`}>
                <TableCell>
                  <UnitCell framework={r.kind} name={r.name} />
                </TableCell>
                <TableCell>
                  <Link to="/templates/$name" params={{ name: template }} className="hover:underline">
                    {template}
                  </Link>
                </TableCell>
                <TableCell>
                  <UsedBy names={by} services={services.filter((s) => s.template === template).map((s) => s.service)} />
                </TableCell>
                <TableCell className="text-muted-foreground tabular-nums">{r.version}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <Pager {...paged.pager} noun="resources" />
      </CardContent>
    </Card>
  )
}
