import { createContext, use, type ReactNode } from "react"

import type * as c from "@/types/api"
import { QuestionDialog } from "@/components/question-dialog"
import { useQuestion } from "@/hooks/use-question"

/** Ask shows the domains a template wants and resolves to whether the user adds them to this machine. */
type Ask = (refusal: c.DomainsError) => Promise<boolean>

const AskContext = createContext<Ask>(() => Promise.resolve(false))

/** useAskDomains is the question DomainsGuard asks; code that creates or starts workspaces reaches it through useApproval. */
export function useAskDomains() {
  return use(AskContext)
}

/**
 * DomainsGuard owns the one dialog that asks before a template's domains join this machine's DNS settings: a
 * template comes from a repository and must not change how names resolve here on its own. Whoever asked waits for
 * "Add" or "Cancel".
 */
export function DomainsGuard({ children }: { children: ReactNode }) {
  const { ask, question, open, answer, onOpenChange } = useQuestion<c.DomainsError>()
  const names = question?.domains.join(" and ") ?? ""

  return (
    <AskContext value={ask}>
      {children}
      <QuestionDialog
        open={open}
        onOpenChange={onOpenChange}
        title={question ? `Add ${names}?` : ""}
        description={
          question
            ? `Template ${question.template} wants localspace to answer ${names} on this machine. The DNS server answers only the names that workspaces use there and passes every other name on, such as the real website. Your system needs a one-time setup afterwards, under DNS in the settings.`
            : ""
        }
        action="Add"
        onAgree={() => {
          answer(true)
        }}
      />
    </AskContext>
  )
}
