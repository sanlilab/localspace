import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { tableSearch } from "@/components/data-table/search"
import { WorkspacePage } from "@/features/workspaces/components/workspace-page"

export const Route = createFileRoute("/workspaces/$name/")({
  // tab and unit pick what the page shows; the services, resources and activity tables keep their sort and filters, with
  // status for services and resources, and event and unit for activity.
  validateSearch: z.object({
    tab: z.string().optional(),
    unit: z.string().optional(),
    ...tableSearch,
    status: z.string().optional(),
    event: z.string().optional(),
  }),
  component: Workspace,
})

function Workspace() {
  const { name } = Route.useParams()
  const { tab = "services", unit } = Route.useSearch()
  const navigate = Route.useNavigate()

  return (
    <WorkspacePage
      name={name}
      tab={tab}
      unit={unit}
      onTab={(t, u) => {
        void navigate({ search: { tab: t, unit: u }, replace: true })
      }}
    />
  )
}
