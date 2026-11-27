import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon, BoxesIcon, DatabaseIcon, FolderGitIcon, ServerIcon, type LucideIcon } from "lucide-react"
import type { ReactNode } from "react"
import { Skeleton } from "skullet/react"

import { useTemplates } from "@/api/templates"
import { useWorkspaces } from "@/api/workspaces"
import { TemplateHeader } from "@/features/templates/components/template-header"
import { TemplateResources } from "@/features/templates/components/template-resources"
import { TemplateServices } from "@/features/templates/components/template-services"
import { sampleTemplates } from "@/lib/samples"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { toneClass, type Tone } from "@/components/tone-tag"
import { cn } from "@/lib/utils"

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
      <Empty>
        <EmptyHeader>
          <EmptyTitle>No template {name}</EmptyTitle>
          <EmptyDescription>
            Templates live in the directories <code>templates</code> lists in config.yaml.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  const t = found ?? sampleTemplates[0]
  const users = (workspaces.data ?? []).filter((w) => w.template === t.name)

  return (
    <>
      <Link
        to="/templates"
        className="flex items-center gap-1.5 self-start text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeftIcon className="size-4" />
        Templates
      </Link>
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
