import type { ReactNode } from "react"

import { Confirm } from "@/components/confirm-dialog"
import { resetResource } from "@/features/workspaces/api/workspaces"

interface ResetResourceProps {
  workspace: string
  resource: string
  /** volume says the resource is a volume, which a reset empties and unpacks its seed archive into again. */
  volume?: boolean
  /** trigger opens the dialog; without one, open and onOpenChange control it, as from a row's action. */
  trigger?: ReactNode
  open?: boolean
  onOpenChange?: (open: boolean) => void
}

/** ResetResource confirms `lo db reset`: the resource is made again from its seed, and what it held is lost. */
export function ResetResource({ workspace, resource, volume = false, ...control }: ResetResourceProps) {
  return (
    <Confirm
      {...control}
      title={`Reset ${resource}?`}
      description={
        volume
          ? "It empties the volume and unpacks its seed archive again, if it has one; everything written to it is lost."
          : "It re-creates the resource from its seed; everything written to it is lost."
      }
      action="Reset"
      run={async () => {
        await resetResource(workspace, resource)

        return `${resource} reset from its seed`
      }}
    />
  )
}
