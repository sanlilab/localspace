import { PlusIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { BusyIcon } from "@/components/ui/spinner"
import { useServiceActions } from "@/features/workspaces/api/services"

/** AbsentServices are the services of the template that the workspace does not have, each with a button that adds it. */
export function AbsentServices({ workspace, services }: { workspace: string; services: string[] }) {
  return (
    <section className="flex flex-wrap items-center gap-2 border-t px-(--card-spacing) py-3">
      <h3 className="text-sm text-muted-foreground">Not in this workspace:</h3>
      {services.map((name) => (
        <AddService key={name} workspace={workspace} service={name} />
      ))}
    </section>
  )
}

function AddService({ workspace, service }: { workspace: string; service: string }) {
  const { up } = useServiceActions(workspace, service)

  return (
    <Button
      variant="outline"
      size="sm"
      aria-label={`Add and start ${service}`}
      disabled={up.isPending}
      onClick={() => {
        up.mutate()
      }}
    >
      <BusyIcon busy={up.isPending}>
        <PlusIcon data-icon="inline-start" />
      </BusyIcon>
      {service}
    </Button>
  )
}
