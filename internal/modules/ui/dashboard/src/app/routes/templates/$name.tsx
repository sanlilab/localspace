import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { tableSearch } from "@/components/data-table/search"

import { TemplatePage } from "@/features/templates/components/template-page"
import { TemplateWorkspaces } from "@/features/workspaces/components/template-workspaces"

export const Route = createFileRoute("/templates/$name")({
  validateSearch: z.object({ ...tableSearch, status: z.string().optional() }),
  component: Template,
})

// A template's page lists the workspaces made from it; the two features meet here, never in each other.
function Template() {
  const { name } = Route.useParams()

  return (
    <TemplatePage name={name}>
      <TemplateWorkspaces template={name} />
    </TemplatePage>
  )
}
