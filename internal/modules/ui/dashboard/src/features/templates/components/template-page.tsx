import { BoxesIcon, DatabaseIcon, FolderGitIcon, ServerIcon, type LucideIcon } from "lucide-react"
import type { ReactNode } from "react"
import { Skeleton } from "skullet/react"

import { useTemplates } from "@/api/templates"
import { useWorkspaces, workspacesOf } from "@/api/workspaces"
import { TemplateHeader } from "@/features/templates/components/template-header"
import { TemplateRepos } from "@/features/templates/components/template-repos"
import { TemplateResources } from "@/features/templates/components/template-resources"
import { TemplateServices } from "@/features/templates/components/template-services"
import { sampleTemplates } from "@/lib/samples"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { BackLink } from "@/components/back-link"
import { EmptyState } from "@/components/empty-state"
import { toneClass, type Tone } from "@/components/tone-tag"
import { cn } from "cn"

interface TemplatePageProps {
  name: string
  /** children are what the app puts under the template: the workspaces made from it. */
  children?: ReactNode
}

/** TemplatePage is one template: what it runs, where its code comes from, and what the app puts under it. */
export function TemplatePage({ name, children }: TemplatePageProps) {
  const templates = useTemplates()
  const workspaces = useWorkspaces()

  const found = templates.data?.find((t) => t.name === name)
  if (templates.data !== undefined && found === undefined) {
    return (
      <EmptyState title={`No template ${name}`}>
        Templates live in the directories <code>templates</code> lists in config.yaml.
      </EmptyState>
    )
  }

  const t = found ?? sampleTemplates[0]
  const users = workspacesOf(workspaces.data, t.name)

  return (
    <>
      <BackLink to="/templates">Templates</BackLink>
      <Skeleton loading={found === undefined} label="Loading the template">
        <div className="flex flex-col gap-6">
          <TemplateHeader template={t} />
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <Count icon={ServerIcon} tone="sky" value={t.services.length} label="services" />
            <Count icon={DatabaseIcon} tone="violet" value={t.resources.length} label="resources" />
            <Count icon={FolderGitIcon} tone="amber" value={t.repos.length} label="repos" />
            <Count icon={BoxesIcon} tone="emerald" value={users.length} label="workspaces" />
          </div>
          <Card>
            <CardHeader>
              <CardTitle>Services</CardTitle>
              <CardDescription>
                What every workspace of {t.name} runs, each from its repo, on{" "}
                {t.defaultRef ? `${t.defaultRef} unless the workspace picks another branch` : "the branch it picks"}.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <TemplateServices template={t} />
            </CardContent>
          </Card>
          {t.resources.length > 0 && (
            <Card>
              <CardHeader>
                <CardTitle>Resources</CardTitle>
                <CardDescription>
                  What each workspace gets its own copy of, or a database on a shared server.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <TemplateResources template={t} />
              </CardContent>
            </Card>
          )}
          {t.repos.length > 0 && (
            <Card>
              <CardHeader>
                <CardTitle>Repos</CardTitle>
                <CardDescription>
                  Where the code of the services comes from; each workspace gets one worktree of every repo, however
                  many services run from it.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <TemplateRepos template={t} />
              </CardContent>
            </Card>
          )}
          {children}
        </div>
      </Skeleton>
    </>
  )
}

interface CountProps {
  icon: LucideIcon
  tone: Exclude<Tone, "ok">
  value: number
  label: string
}

/** Count is one of a template's totals, in a tinted tile with its icon. */
function Count({ icon: Icon, tone, value, label }: CountProps) {
  return (
    <div className={cn("flex items-center gap-2 rounded-lg border px-2.5 py-2", toneClass[tone])}>
      <Icon className="size-4 shrink-0" />
      <div className="flex flex-col leading-tight">
        <span className="text-base font-semibold tabular-nums">{value}</span>
        <span className="text-xs opacity-80">{label}</span>
      </div>
    </div>
  )
}
