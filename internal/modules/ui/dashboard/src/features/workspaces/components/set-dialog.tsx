import { useState, type ReactNode } from "react"
import { toast } from "sonner"

import { useTemplates } from "@/api/templates"
import { RemoteChoice } from "@/components/remote-choice"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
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
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { BusyIcon } from "@/components/ui/spinner"
import { useSet } from "@/features/workspaces/api/sources"
import { ApiError } from "@/lib/api-client"
import type * as c from "@/types/api"
import { currentChoice, remoteRequest, type UnitChoice } from "@/utils/remote-pick"

interface SetDialogProps {
  workspace: c.Workspace
  /** title and description say what the dialog changes. */
  title: string
  description: string
  /** trigger is the button that opens it. */
  trigger: ReactNode
  /** source is the repo whose branch or checkout the dialog changes. */
  source?: c.Source
  /** units are the services and resources whose place the dialog changes: here, on a remote, or at a URL. */
  units?: string[]
}

const noUnits: string[] = []

/** remoteOf is the remote the workspace has a unit on, when it runs elsewhere. */
function remoteOf(w: c.Workspace, unit: string) {
  return w.services.find((s) => s.name === unit)?.remote ?? w.resources.find((r) => r.name === unit)?.remote
}

/**
 * SetDialog is `lo set`: a repo's branch or checkout, and for each service or resource where it runs, which are the
 * choices `lo new` offers. When a worktree holds unsaved work it offers --force.
 */
export function SetDialog({ workspace, title, description, trigger, source, units = noUnits }: SetDialogProps) {
  const [open, setOpen] = useState(false)
  const [ref, setRef] = useState(source?.ref ?? "")
  const [choices, setChoices] = useState<Record<string, UnitChoice>>({})
  const [refusal, setRefusal] = useState<string | null>(null)
  const set = useSet(workspace.name)
  const template = (useTemplates().data ?? []).find((t) => t.name === workspace.template)
  const known = [...(template?.services ?? []), ...(template?.resources ?? [])].filter((u) => units.includes(u.name))
  const now = (unit: string) => currentChoice(remoteOf(workspace, unit))
  const { picks, attrs } = remoteRequest(choices, now)

  if (source !== undefined) {
    picks[source.repo] = ref
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        setRef(source?.ref ?? "")
        setChoices({})
        setRefusal(null)
        set.reset()
      }}
    >
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent>
        <form
          className="flex flex-col gap-6"
          onSubmit={(e) => {
            e.preventDefault()
            set.mutate(
              { picks, attrs, force: refusal !== null },
              {
                onSuccess: (r) => {
                  toast.success(`${workspace.name} is changed`, { description: r.warnings.join("\n") || undefined })
                  setOpen(false)
                },
                onError: (error) => {
                  if (error instanceof ApiError && error.conflict) {
                    setRefusal(error.message)
                  }
                },
              }
            )
          }}
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            {source !== undefined && (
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
                <FieldDescription>A branch name, or the path of a checkout already on this machine.</FieldDescription>
              </Field>
            )}
            {known.map((u) => (
              <Field key={u.name}>
                <FieldLabel htmlFor={`set-${u.name}`}>Where {u.name} runs</FieldLabel>
                <RemoteChoice
                  id={`set-${u.name}`}
                  unit={u.name}
                  remotes={u.remotes ?? []}
                  declared={"attrs" in u ? u.attrs : undefined}
                  current={remoteOf(workspace, u.name)}
                  localLabel={source === undefined ? "Local" : `Local, on ${ref}`}
                  value={choices[u.name] ?? now(u.name)}
                  onChange={(v) => {
                    setChoices({ ...choices, [u.name]: v })
                    setRefusal(null)
                  }}
                  className="w-full"
                />
              </Field>
            ))}
          </FieldGroup>
          {set.error && (
            <Alert variant="destructive">
              <AlertTitle>{refusal === null ? "Could not change it" : "Unsaved work"}</AlertTitle>
              <AlertDescription>{set.error.message}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button
              type="submit"
              variant={refusal === null ? "default" : "destructive"}
              disabled={set.isPending || Object.keys(picks).length === 0}
            >
              <BusyIcon busy={set.isPending} data-icon="inline-start" />
              {refusal === null ? "Apply" : "Apply anyway"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
