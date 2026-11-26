import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useState, type ReactNode } from "react"
import { toast } from "sonner"

import { ApiError, keys } from "@/api/client"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

interface ConfirmProps {
  /** trigger opens the dialog; without one, open and onOpenChange control it, as from a menu item. */
  trigger?: ReactNode
  open?: boolean
  onOpenChange?: (open: boolean) => void
  title: string
  description: ReactNode
  /** action labels the confirming button, such as "Remove". */
  action: string
  /** run makes the change, with force after the user overrode a refusal; it returns the success message. */
  run: (force: boolean) => Promise<string>
}

/**
 * Confirm asks before a destructive change. When the server refuses it with a conflict, such as unsaved work in a
 * worktree, it shows why and offers to repeat it with force, as the CLI's --force does.
 */
export function Confirm({
  trigger,
  title,
  description,
  action,
  run,
  ...control
}: ConfirmProps) {
  const client = useQueryClient()
  const [ownOpen, setOwnOpen] = useState(false)
  const [refusal, setRefusal] = useState<string | null>(null)
  const open = control.open ?? ownOpen
  const setOpen = (o: boolean) => {
    ;(control.onOpenChange ?? setOwnOpen)(o)
    setRefusal(null)
  }

  const change = useMutation({
    mutationFn: run,
    onSuccess: (message) => {
      toast.success(message)
      setOpen(false)
    },
    onError: (error) => {
      if (error instanceof ApiError && error.conflict && refusal === null) {
        setRefusal(error.message)

        return
      }

      toast.error(error.message)
      setOpen(false)
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.workspaces })
      void client.invalidateQueries({ queryKey: keys.shared })
    },
  })

  return (
    <AlertDialog open={open} onOpenChange={setOpen}>
      {trigger !== undefined && (
        <AlertDialogTrigger asChild>{trigger}</AlertDialogTrigger>
      )}
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {refusal === null ? title : `${title} anyway?`}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {refusal ?? description}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <Button
            variant="destructive"
            disabled={change.isPending}
            onClick={() => {
              change.mutate(refusal !== null)
            }}
          >
            {change.isPending && <Spinner data-icon="inline-start" />}
            {refusal === null ? action : `${action} anyway`}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
