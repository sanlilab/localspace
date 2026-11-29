import { createContext, use, useCallback, useRef, useState, type ReactNode } from "react"

import type * as c from "@/types/api"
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { formatBytes } from "@/lib/usage"
import { cn } from "@/lib/utils"

/** Ask shows a start the machine looks short for and resolves to whether the user starts it anyway. */
type Ask = (need: c.StartNeed) => Promise<boolean>

const AskContext = createContext<Ask>(() => Promise.resolve(false))

/** useAskToStart is the question StartGuard asks; start code reaches it through useGuardedStart. */
export function useAskToStart() {
  return use(AskContext)
}

/**
 * StartGuard owns the one dialog that warns before a start this machine has too little free memory or disk for, and
 * says so to whoever asked: they wait for "Start anyway" or "Cancel".
 */
export function StartGuard({ children }: { children: ReactNode }) {
  const [need, setNeed] = useState<c.StartNeed | null>(null)
  const [open, setOpen] = useState(false)
  const settle = useRef<((anyway: boolean) => void) | null>(null)

  const ask = useCallback<Ask>(
    (n) =>
      new Promise((resolve) => {
        // A second question while one is open declines the first.
        settle.current?.(false)
        settle.current = resolve
        setNeed(n)
        setOpen(true)
      }),
    []
  )

  const answer = (anyway: boolean) => {
    settle.current?.(anyway)
    settle.current = null
    setOpen(false)
  }

  return (
    <AskContext value={ask}>
      {children}
      <AlertDialog
        open={open}
        onOpenChange={(o) => {
          if (!o) {
            answer(false)
          }
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{need ? `${need.workspace} may not fit on this machine` : ""}</AlertDialogTitle>
            <AlertDialogDescription>
              {need ? `Workspaces of ${need.template} used more on average than this machine has free now.` : ""}
            </AlertDialogDescription>
          </AlertDialogHeader>
          {need && <Needs need={need} />}
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                answer(true)
              }}
            >
              Start anyway
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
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
            <TableCell
              className={cn(
                "text-right tabular-nums",
                r.needed > r.free && "font-medium text-red-600 dark:text-red-400"
              )}
            >
              {formatBytes(r.free)}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
