import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { NewWorkspacePage } from "@/features/new-workspace/components/new-workspace-page"

export const Route = createFileRoute("/new")({
  validateSearch: z.object({ template: z.string().optional() }),
  component: NewWorkspace,
})

function NewWorkspace() {
  const { template } = Route.useSearch()

  return <NewWorkspacePage template={template} />
}
