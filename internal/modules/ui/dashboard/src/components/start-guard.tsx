import { createContext, use, type ReactNode } from "react"

import type * as c from "@/types/api"
import { QuestionDialog } from "@/components/question-dialog"
import { signalText } from "@/components/tone-tag"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useQuestion } from "@/hooks/use-question"
import { formatBytes } from "@/lib/usage"
import { cn } from "cn"

/** Ask shows a start the machine looks short for and resolves to whether the user starts it anyway. */
type Ask = (need: c.StartNeed) => Promise<boolean>

const AskContext = createContext<Ask>(() => Promise.resolve(false))

/** useAskToStart is the question StartGuard asks; code that starts workspaces reaches it through useApproval. */
export function useAskToStart() {
  return use(AskContext)
}

/**
 * StartGuard owns the one dialog that warns before a start this machine has too little free memory or disk for, and
 * says so to whoever asked: they wait for "Start anyway" or "Cancel".
 */
export function StartGuard({ children }: { children: ReactNode }) {
  const { ask, question: need, open, answer, onOpenChange } = useQuestion<c.StartNeed>()

  return (
    <AskContext value={ask}>
      {children}
      <QuestionDialog
        open={open}
        onOpenChange={onOpenChange}
        title={need ? `${need.workspace} may not fit on this machine` : ""}
        description={need ? `Workspaces of ${need.template} used more on average than this machine has free now.` : ""}
        action="Start anyway"
        onAgree={() => {
          answer(true)
        }}
      >
        {need && <Needs need={need} />}
      </QuestionDialog>
    </AskContext>
  )
}

/** Needs lists what the start takes on average against what is free, for the measures it has data for. */
function Needs({ need }: { need: c.StartNeed }) {
  const rows = [
    { label: "Memory", needed: need.memory, free: need.memoryFree },
    { label: "Disk", needed: need.disk, free: need.diskFree },
  ].filter((r) => r.needed > 0)

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead />
          <TableHead className="text-right">Needs on average</TableHead>
          <TableHead className="text-right">Free</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.label}>
            <TableCell className="font-medium">{r.label}</TableCell>
            <TableCell className="text-right tabular-nums">{formatBytes(r.needed)}</TableCell>
            <TableCell className={cn("text-right tabular-nums", r.needed > r.free && `font-medium ${signalText.bad}`)}>
              {formatBytes(r.free)}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
