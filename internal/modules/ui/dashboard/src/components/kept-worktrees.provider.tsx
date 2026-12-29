import { CircleCheckIcon, GitBranchIcon } from "lucide-react"
import { createContext, use, useCallback, type ReactNode } from "react"

import type * as c from "@/types/api"
import { RepoAvatar } from "@/components/repo-avatar"
import { signalText } from "@/components/tone-tag"
import { Badge } from "@/components/ui/badge"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogMedia,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useQuestion } from "@/hooks/use-question"

const TellContext = createContext<(removal: c.Removal) => unknown>(() => null)

/** useTellKept shows which worktrees a removal left on the disk, and who uses them; nothing when it left none. */
export function useTellKept() {
  return use(TellContext)
}

/**
 * KeptWorktreesProvider owns the dialog that a removal ends with when worktrees stay. It is above the pages, because
 * the page of a workspace closes when the workspace is removed.
 */
export function KeptWorktreesProvider({ children }: { children: ReactNode }) {
  const { ask, question: removal, open, onOpenChange } = useQuestion<c.Removal>()
  const kept = removal?.keptWorktrees ?? []
  const tell = useCallback(
    (r: c.Removal) => {
      if ((r.keptWorktrees ?? []).length > 0) {
        void ask(r)
      }
    },
    [ask]
  )

  return (
    <TellContext value={tell}>
      {children}
      <AlertDialog open={open} onOpenChange={onOpenChange}>
        <AlertDialogContent className="data-[size=default]:sm:max-w-md">
          <AlertDialogHeader>
            <AlertDialogMedia className={signalText.ok}>
              <CircleCheckIcon />
            </AlertDialogMedia>
            <AlertDialogTitle>{removal?.workspace} is removed</AlertDialogTitle>
            <AlertDialogDescription>
              The code of {kept.length === 1 ? "one repository" : `${kept.length} repositories`} stays, because other
              workspaces still use it.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <ul className="max-h-60 divide-y overflow-y-auto rounded-lg border">
            {kept.map((k) => (
              <KeptRow key={k.path} kept={k} />
            ))}
          </ul>
          <p className="text-xs text-muted-foreground">
            You do not need to do anything. The code is deleted with the last workspace that uses it.
          </p>
          <AlertDialogFooter>
            <AlertDialogAction>Got it</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </TellContext>
  )
}

/** KeptRow is one repository whose code stays: its branch, and the workspaces that use it. Its title is the directory. */
function KeptRow({ kept }: { kept: c.KeptWorktree }) {
  return (
    <li title={kept.path} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-3 py-2.5">
      <span className="flex min-w-0 items-center gap-2.5">
        <RepoAvatar name={kept.repo} className="size-8" />
        <span className="min-w-0">
          <span className="block truncate text-sm font-medium">{kept.repo}</span>
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <GitBranchIcon className="size-3 shrink-0" />
            <span className="truncate">{kept.ref}</span>
          </span>
        </span>
      </span>
      <span className="flex flex-wrap items-center gap-1.5">
        <span className="text-xs text-muted-foreground">Used by</span>
        {kept.usedBy.map((name) => (
          <Badge key={name} variant="secondary">
            {name}
          </Badge>
        ))}
      </span>
    </li>
  )
}
