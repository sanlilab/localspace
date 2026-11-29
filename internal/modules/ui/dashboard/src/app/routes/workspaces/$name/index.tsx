import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { WorkspacePage } from "@/features/workspaces/components/workspace-page"

export const Route = createFileRoute("/workspaces/$name/")({
  validateSearch: z.object({ tab: z.string().optional(), unit: z.string().optional() }),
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
