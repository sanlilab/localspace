import { useMutation, useQueryClient } from "@tanstack/react-query"
import { GitBranchIcon } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"

import { ApiError, api, keys } from "@/api/client"
import type * as c from "@/api/contract"
import { RepoAvatar } from "@/components/repo-avatar"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"

export function SourcesTab({ workspace }: { workspace: c.Workspace }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Repo</TableHead>
          <TableHead>Ref</TableHead>
          <TableHead>Commit</TableHead>
          <TableHead>Checkout</TableHead>
          <TableHead>Services</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {workspace.sources.map((s) => (
          <TableRow key={s.repo}>
            <TableCell>
              <span className="flex items-center gap-2.5">
                <RepoAvatar remote={s.remote} name={s.repo} />
                {s.remote?.url ? (
                  <a
                    href={s.remote.url}
                    target="_blank"
                    rel="noreferrer"
                    className="font-medium hover:underline"
                  >
                    {s.repo}
                  </a>
                ) : (
                  <span className="font-medium">{s.repo}</span>
                )}
              </span>
            </TableCell>
            <TableCell>
              <span className="flex items-center gap-2">
                {s.ref}
                <Badge variant="outline">{s.chosenBy}</Badge>
              </span>
            </TableCell>
            <TableCell className="font-mono text-xs">
              {s.commit.slice(0, 12)}
            </TableCell>
            <TableCell
              className="max-w-64 truncate text-muted-foreground"
              title={s.worktree ?? s.path}
            >
              {s.location}
              {s.owned ? ", owned" : ""} {s.worktree ?? s.path}
            </TableCell>
            <TableCell>{s.services.join(", ")}</TableCell>
            <TableCell>
              <SwitchDialog workspace={workspace.name} source={s} />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** SwitchDialog is `lo set <repo>=<ref>`; when the worktree holds unsaved work it offers --force. */
function SwitchDialog({
  workspace,
  source,
}: {
  workspace: string
  source: c.Source
}) {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)
  const [ref, setRef] = useState(source.ref)
  const [refusal, setRefusal] = useState<string | null>(null)

  const set = useMutation({
    mutationFn: (force: boolean) =>
      api.set(workspace, { [source.repo]: ref }, force),
    onSuccess: (r) => {
      toast.success(`${source.repo} is on ${ref}`, {
        description: r.warnings.join("\n") || undefined,
      })
      setOpen(false)
    },
    onError: (error) => {
      if (error instanceof ApiError && error.conflict) {
        setRefusal(error.message)
      }
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.workspaces })
    },
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        setRef(source.ref)
        setRefusal(null)
        set.reset()
      }}
    >
      <DialogTrigger asChild>
        <Button variant="ghost" size="sm">
          <GitBranchIcon data-icon="inline-start" />
          Switch
        </Button>
      </DialogTrigger>
      <DialogContent>
        <form
          className="flex flex-col gap-6"
          onSubmit={(e) => {
            e.preventDefault()
            set.mutate(refusal !== null)
          }}
        >
          <DialogHeader>
            <DialogTitle>Switch {source.repo}</DialogTitle>
            <DialogDescription>
              The workspace keeps its data; services running from {source.repo}{" "}
              restart or rebuild on the new source.
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="ref">Branch or checkout path</FieldLabel>
              <Input
                id="ref"
                value={ref}
                onChange={(e) => {
                  setRef(e.target.value)
                  setRefusal(null)
                }}
              />
              <FieldDescription>
                A branch name, or the path of a checkout already on this
                machine.
              </FieldDescription>
            </Field>
          </FieldGroup>
          {set.error && (
            <Alert variant="destructive">
              <AlertTitle>
                {refusal === null ? "Could not switch" : "Unsaved work"}
              </AlertTitle>
              <AlertDescription>{set.error.message}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button
              type="submit"
              variant={refusal === null ? "default" : "destructive"}
              disabled={set.isPending}
            >
              {set.isPending && <Spinner data-icon="inline-start" />}
              {refusal === null ? "Switch" : "Switch anyway"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
