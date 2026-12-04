import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { tableSearch } from "@/components/data-table/search"
import { UnitPage } from "@/features/workspaces/components/unit-page"

export const Route = createFileRoute("/workspaces/$name/units/$unit")({
  validateSearch: z.object({ tab: z.string().optional(), ...tableSearch, status: z.string().optional() }),
  component: Unit,
})

function Unit() {
  const { name, unit } = Route.useParams()
  const { tab = "logs" } = Route.useSearch()
  const navigate = Route.useNavigate()

  return (
    <UnitPage
      name={name}
      unit={unit}
      tab={tab}
      onTab={(t) => {
        void navigate({ search: { tab: t }, replace: true })
      }}
    />
  )
}
