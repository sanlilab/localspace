import { toast } from "sonner"

import { useWorkspaceChange } from "@/api/workspaces"

/**
 * useAct runs a state change: it refreshes the workspace queries when it ends and reports the outcome in a toast.
 * The events stream refreshes them too; this covers a change that records no event.
 */
// A defaults to void, so an action that takes nothing is called as mutate().
export function useAct<A = void, R = unknown>(fn: (args: A) => Promise<R>, done: (result: R, args: A) => string) {
  return useWorkspaceChange(fn, {
    onSuccess: (result, args) => {
      toast.success(done(result, args))
    },
    onError: (error) => {
      toast.error(error.message)
    },
  })
}
