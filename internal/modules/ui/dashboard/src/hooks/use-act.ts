import { useWorkspaceChange } from "@/api/workspaces"
import { StartDeclined } from "@/hooks/use-guarded-start"
import { toastError, toasts } from "@/lib/toasts"

/**
 * useAct runs a state change: it refreshes the workspace queries when it ends and reports the outcome in a toast.
 * The events stream refreshes them too; this covers a change that records no event.
 */
// A defaults to void, so an action that takes nothing is called as mutate().
export function useAct<A = void, R = unknown>(fn: (args: A) => Promise<R>, done: (result: R, args: A) => string) {
  return useWorkspaceChange(fn, {
    onSuccess: toasts(done).onSuccess,
    onError: (error) => {
      // Cancelling the warning before a start is an answer, not a failure.
      if (error instanceof StartDeclined) {
        return
      }

      toastError(error)
    },
  })
}
