import { Link } from "@tanstack/react-router"
import { DatabaseIcon, LayoutTemplateIcon, PlusIcon, ServerIcon } from "lucide-react"

import { Count } from "@/components/count.block"
import { Button } from "@/components/ui/button"
import { ProfileResourcesCard } from "@/features/profiles/components/profile-resources.card"
import { ProfileServicesCard } from "@/features/profiles/components/profile-services.card"
import { ProfileTile } from "@/features/profiles/components/profile-tile.block"
import { andList } from "@/utils/names.util"
import type { PartResource, PartService } from "@/utils/profile-parts.types"

interface ProfileBlockProps {
  name: string
  templates: string[]
  usable: boolean
  services: PartService[]
  resources: PartResource[]
}

/** ProfileBlock is a profile as the page of a template shows a template: its name, its totals and its tables. */
export function ProfileBlock({ name, templates, usable, services, resources }: ProfileBlockProps) {
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center gap-4">
        <ProfileTile large />
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="font-heading text-2xl font-semibold">{name}</h1>
          <p className="text-sm text-muted-foreground">
            From {andList(templates)}
            {!usable && ". A template with problems makes no workspaces; its page lists them."}
          </p>
        </div>
        {usable && (
          <Button className="ml-auto" asChild>
            <Link to="/new" search={{ profile: name }}>
              <PlusIcon data-icon="inline-start" />
              New workspace
            </Link>
          </Button>
        )}
      </div>
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-3">
        <Count icon={ServerIcon} tone="sky" value={services.length} label="services" />
        <Count icon={DatabaseIcon} tone="violet" value={resources.length} label="resources" />
        <Count icon={LayoutTemplateIcon} tone="amber" value={templates.length} label="templates" />
      </div>
      <ProfileServicesCard services={services} />
      {resources.length > 0 && <ProfileResourcesCard resources={resources} services={services} />}
    </div>
  )
}
