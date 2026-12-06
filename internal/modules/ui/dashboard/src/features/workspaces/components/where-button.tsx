import { CloudIcon } from "lucide-react"

import { useTemplates } from "@/api/templates"
import { Button } from "@/components/ui/button"
import { SetDialog } from "@/features/workspaces/components/set-dialog"
import type * as c from "@/types/api"
import { hasSources } from "@/utils/remote-pick"

/**
 * WhereButton opens the choice of where a service or resource runs: here, on a remote, or at a URL. Only a unit
 * whose template lists remotes can move off this machine from the dashboard, or one that runs elsewhere already and
 * can come back.
 */
export function WhereButton({ workspace, unit }: { workspace: c.Workspace; unit: string }) {
  const template = (useTemplates().data ?? []).find((t) => t.name === workspace.template)
  const remotes = [...(template?.services ?? []), ...(template?.resources ?? [])].find((u) => u.name === unit)?.remotes
  const elsewhere = [...workspace.services, ...workspace.resources].some(
    (u) => u.name === unit && u.remote !== undefined
  )

  if ((remotes === undefined || remotes.length === 0) && !elsewhere) {
    return null
  }

  return (
    <SetDialog
      workspace={workspace}
      units={[unit]}
      title={`Where ${unit} runs`}
      description={`Run ${unit} here, on a remote the template lists, or at a URL. localspace never starts or stops a remote, and a unit moved off this machine keeps its data.`}
      trigger={
        <Button variant="outline">
          <CloudIcon data-icon="inline-start" />
          Where it runs
        </Button>
      }
    />
  )
}

/**
 * SourceButton opens the choice of which source an external part reaches: the order of its sources, a workspace, a
 * remote or a URL. A part with a single URL has no choice, so it shows nothing.
 */
export function SourceButton({ workspace, part }: { workspace: c.Workspace; part: string }) {
  const template = (useTemplates().data ?? []).find((t) => t.name === workspace.template)
  const known = template?.external?.find((e) => e.name === part)

  if (known === undefined || !hasSources(known)) {
    return null
  }

  return (
    <SetDialog
      workspace={workspace}
      parts={[part]}
      title={`Source of ${part}`}
      description={`Choose what ${part} reaches: the first source of the template that is available, a workspace on this machine, a remote of the template, or a URL. A service that reads it takes the new source when it restarts.`}
      trigger={
        <Button variant="outline">
          <CloudIcon data-icon="inline-start" />
          Change source
        </Button>
      }
    />
  )
}
