import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { NewWorkspacePage } from "@/features/new-workspace/components/new-workspace-page"

export const Route = createFileRoute("/new")({
  validateSearch: z.object({ template: z.string().optional(), profile: z.string().optional() }),
  component: NewWorkspace,
})

function NewWorkspace() {
  const { template, profile } = Route.useSearch()

  // Another start in the address begins the form anew.
  return <NewWorkspacePage key={`${template ?? ""}/${profile ?? ""}`} template={template} profile={profile} />
}
