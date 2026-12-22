import { createContext, use, type ReactNode } from "react"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useQuestion } from "@/hooks/use-question"
import { DepsWith, DepsWithout, type Deps, type NeedsError } from "@/types/api"

/** Ask shows what the services being added need and resolves to the user's choice, or false on "Cancel". */
type Ask = (refusal: NeedsError) => Promise<Deps | false>

const AskContext = createContext<Ask>(() => Promise.resolve(false))

/** useAskNeeds is the question NeedsGuard asks; code that starts services reaches it through useApproval. */
export function useAskNeeds() {
  return use(AskContext)
}

/**
 * NeedsGuard owns the one dialog that asks what to do when a service joins a workspace and needs services that the
 * workspace does not have: add those too, or go on without them.
 */
export function NeedsGuard({ children }: { children: ReactNode }) {
  const { ask, question, open, answer, onOpenChange } = useQuestion<NeedsError, Deps>()
  const add = question?.add.join(" and ") ?? ""
  const reason = question?.services.map((s) => `${s.service} needs ${s.needs.join(" and ")}`).join("; ") ?? ""

  return (
    <AskContext value={ask}>
      {children}
      <AlertDialog open={open} onOpenChange={onOpenChange}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{reason}</AlertDialogTitle>
            <AlertDialogDescription>
              The workspace does not have {add}. Without {question?.add.length === 1 ? "it" : "them"}, the variables
              that read {question?.add.length === 1 ? "it" : "them"} are not set.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="outline"
              onClick={() => {
                answer(DepsWithout)
              }}
            >
              Go on without
            </AlertDialogAction>
            <AlertDialogAction
              onClick={() => {
                answer(DepsWith)
              }}
            >
              Add {add} too
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </AskContext>
  )
}
