import { createContext, use, type ReactNode } from "react"

import { QuestionDialog } from "@/components/question-dialog"
import { useQuestion } from "@/hooks/use-question"

/** Stop is a stop that another workspace's running services refuse: the workspace and the server's message. */
interface Stop {
  workspace: string
  message: string
}

/** Ask shows a refused stop and resolves to whether the user stops anyway. */
type Ask = (stop: Stop) => Promise<boolean>

const AskContext = createContext<Ask>(() => Promise.resolve(false))

/** useAskToStop is the question DownGuard asks; stop code reaches it through useGuardedDown. */
export function useAskToStop() {
  return use(AskContext)
}

/**
 * DownGuard owns the one dialog that asks before a stop that other workspaces' running services still use, and says
 * so to whoever asked: they wait for "Stop anyway" or "Cancel".
 */
export function DownGuard({ children }: { children: ReactNode }) {
  const { ask, question: stop, open, answer, onOpenChange } = useQuestion<Stop>()

  return (
    <AskContext value={ask}>
      {children}
      <QuestionDialog
        open={open}
        onOpenChange={onOpenChange}
        title={stop ? `${stop.workspace} is in use` : ""}
        description={stop?.message ?? ""}
        action="Stop anyway"
        onAgree={() => {
          answer(true)
        }}
      />
    </AskContext>
  )
}
