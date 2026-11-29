import { createFileRoute } from "@tanstack/react-router"

import { TemplatePage } from "@/features/templates/components/template-page"
import { TemplateWorkspaces } from "@/features/workspaces/components/template-workspaces"

export const Route = createFileRoute("/templates/$name")({ component: Template })

// A template's page lists the workspaces made from it; the two features meet here, never in each other.
function Template() {
  const { name } = Route.useParams()

  return (
    <TemplatePage name={name}>
      <TemplateWorkspaces template={name} />
    </TemplatePage>
  )
}
