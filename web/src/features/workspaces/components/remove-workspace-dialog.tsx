import { Confirm } from "@/components/confirm-dialog"
import { api } from "@/lib/api-client"

interface RemoveProps {
  name: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onRemoved?: () => void
}

/** RemoveWorkspace confirms `lo rm`, and offers --force when a worktree holds unsaved work. */
export function RemoveWorkspace({ name, onRemoved, ...control }: RemoveProps) {
  return (
    <Confirm
      {...control}
      title={`Remove ${name}?`}
      description="It stops its services, drops its resources and their data, and removes the worktrees it owns."
      action="Remove"
      run={async (force) => {
        const r = await api.remove(name, force)
        onRemoved?.()

        return `${r.workspace} removed`
      }}
    />
  )
}
