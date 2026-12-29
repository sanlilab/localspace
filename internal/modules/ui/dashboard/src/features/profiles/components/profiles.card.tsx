import { Link, useNavigate } from "@tanstack/react-router"
import { PlusIcon } from "lucide-react"

import { DataTable, type ColumnSpec, type FacetSpec } from "@/components/data-table/data-table"
import { frameworkLabel } from "@/components/framework-logo"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { TableCell, TableRow } from "@/components/ui/table"
import { UnitLogos } from "@/components/unit-logos"
import { ProfileTile } from "@/features/profiles/components/profile-tile.block"
import { TemplateTags } from "@/features/profiles/components/template-tags.block"
import type { ProfileRow } from "@/features/profiles/utils/profile.types"
import { stopRowClick } from "@/utils/rows"

const columns: ColumnSpec<ProfileRow>[] = [
  { id: "name", header: "Profile", className: "w-[28%]", sort: { by: "name", value: (p) => p.name } },
  {
    id: "services",
    header: "Services",
    className: "w-[20%]",
    sort: { by: "number", value: (p) => p.services.length },
  },
  {
    id: "resources",
    header: "Resources",
    className: "w-[20%]",
    sort: { by: "number", value: (p) => p.resources.length },
  },
  { id: "templates", header: "Templates", sort: { by: "number", value: (p) => p.templates.length } },
]

const facets: FacetSpec<ProfileRow>[] = [
  { id: "template", label: "Template", all: "All templates", value: (p) => p.templates, several: true },
]

const search = { placeholder: "Search profiles", text: (p: ProfileRow) => p.name }

/** ProfilesCard lists the profiles as the templates above them; a row opens the profile's page. */
export function ProfilesCard({ profiles }: { profiles: ProfileRow[] }) {
  const navigate = useNavigate()

  return (
    <Card>
      <CardHeader>
        <CardTitle>Profiles</CardTitle>
        <CardDescription>
          Services that you start together, from one template or several. A template lists the profiles of each service,
          or of all of them at once.
        </CardDescription>
      </CardHeader>
      <CardContent className="card-flush">
        <DataTable
          data={profiles}
          columns={columns}
          search={search}
          facets={facets}
          rowId={(p) => p.name}
          defaultSort={{ id: "name", desc: false }}
          noun="profiles"
          prefix="profile"
          actions
          renderRow={(p) => (
            <TableRow
              className="cursor-pointer"
              onClick={() => {
                void navigate({ to: "/profiles/$name", params: { name: p.name } })
              }}
            >
              <TableCell>
                <div className="flex items-center gap-2.5">
                  <ProfileTile />
                  <Link to="/profiles/$name" params={{ name: p.name }} className="truncate font-medium hover:underline">
                    {p.name}
                  </Link>
                </div>
              </TableCell>
              <TableCell>
                <UnitLogos
                  items={p.services.map((s, i) => ({
                    // Two templates can have a service of the same name.
                    key: `${s.name}-${String(i)}`,
                    label: `${s.name} · ${frameworkLabel(s.framework, s.run)}`,
                    framework: s.framework,
                    run: s.run,
                  }))}
                  count={p.services.length}
                />
              </TableCell>
              <TableCell>
                <UnitLogos
                  items={p.resources.map((r, i) => ({
                    key: `${r.name}-${String(i)}`,
                    label: `${r.name} · ${frameworkLabel(r.kind)}`,
                    framework: r.kind,
                  }))}
                  count={p.resources.length}
                />
              </TableCell>
              <TableCell onClick={stopRowClick}>
                <TemplateTags templates={p.templates} />
              </TableCell>
              <TableCell onClick={stopRowClick}>
                {p.usable && (
                  <Button size="sm" variant="outline" asChild>
                    <Link to="/new" search={{ profile: p.name }}>
                      <PlusIcon data-icon="inline-start" className="text-emerald-600" />
                      Workspace
                    </Link>
                  </Button>
                )}
              </TableCell>
            </TableRow>
          )}
        />
      </CardContent>
    </Card>
  )
}
