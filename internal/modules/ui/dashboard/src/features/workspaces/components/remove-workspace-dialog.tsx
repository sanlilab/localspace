import { Confirm } from "@/components/confirm-dialog"
import { useTellKept } from "@/components/kept-worktrees.provider"
import { removedMessage, removeWorkspace } from "@/features/workspaces/api/workspaces"

interface RemoveProps {
  name: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onRemoved?: () => void
}

/** RemoveWorkspace confirms `lo rm`, and offers --force when a worktree holds unsaved work. What stays for others is told after it. */
export function RemoveWorkspace({ name, onRemoved, ...control }: RemoveProps) {
  const tellKept = useTellKept()

  return (
    <Confirm
      {...control}
      title={`Remove ${name}?`}
      description="It stops its services, drops its resources and their data, and removes the worktrees that only it uses."
      action="Remove"
      run={async (force) => {
        const r = await removeWorkspace(name, force)
        onRemoved?.()
        tellKept(r)

        return removedMessage(r)
      }}
    />
  )
}
