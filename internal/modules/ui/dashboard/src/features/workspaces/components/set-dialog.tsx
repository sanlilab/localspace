import { useState, type ReactNode } from "react"
import { toast } from "sonner"

import { useTemplates } from "@/api/templates"
import { ExternalChoice } from "@/components/external-choice"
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
import { currentChoice, currentExternalChoice, hasSources, remoteRequest, type UnitChoice } from "@/utils/remote-pick"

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
  /** parts are the external parts whose source the dialog changes: the order of their sources, a workspace, a remote or a URL. */
  parts?: string[]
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
export function SetDialog({
  workspace,
  title,
  description,
  trigger,
  source,
  units = noUnits,
  parts = noUnits,
}: SetDialogProps) {
  const [open, setOpen] = useState(false)
  const [ref, setRef] = useState(source?.ref ?? "")
  const [choices, setChoices] = useState<Record<string, UnitChoice>>({})
  const [refusal, setRefusal] = useState<string | null>(null)
  const set = useSet(workspace.name)
  const template = (useTemplates().data ?? []).find((t) => t.name === workspace.template)
  const known = [...(template?.services ?? []), ...(template?.resources ?? [])].filter((u) => units.includes(u.name))
  const externals = (template?.external ?? []).filter((e) => parts.includes(e.name) && hasSources(e))
  const now = (unit: string) =>
    parts.includes(unit)
      ? currentExternalChoice(workspace.external?.find((x) => x.name === unit))
      : currentChoice(remoteOf(workspace, unit))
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
                  if (error instanceof ApiError && error.forceable) {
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
              <UnitField
                key={u.name}
                workspace={workspace}
                unit={u}
                localLabel={source === undefined ? "Local" : `Local, on ${ref}`}
                value={choices[u.name] ?? now(u.name)}
                onChange={(v) => {
                  setChoices({ ...choices, [u.name]: v })
                  setRefusal(null)
                }}
              />
            ))}
            {externals.map((e) => (
              <PartField
                key={e.name}
                workspace={workspace.name}
                part={e}
                value={choices[e.name] ?? now(e.name)}
                onChange={(v) => {
                  setChoices({ ...choices, [e.name]: v })
                  setRefusal(null)
                }}
              />
            ))}
          </FieldGroup>
          {set.error && <Refused error={set.error} unsaved={refusal !== null} />}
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

interface PartFieldProps {
  workspace: string
  part: c.TemplateExternal
  value: UnitChoice
  onChange: (value: UnitChoice) => void
}

/** PartField is the choice of what one external part of the workspace reaches. */
function PartField({ workspace, part, value, onChange }: PartFieldProps) {
  return (
    <Field>
      <FieldLabel htmlFor={`set-${part.name}`}>Source of {part.name}</FieldLabel>
      <ExternalChoice
        id={`set-${part.name}`}
        part={part.name}
        sources={part.sources ?? []}
        exclude={workspace}
        value={value}
        onChange={onChange}
        className="w-full"
      />
    </Field>
  )
}

interface UnitFieldProps {
  workspace: c.Workspace
  unit: c.TemplateService | c.TemplateResource
  localLabel: string
  value: UnitChoice
  onChange: (value: UnitChoice) => void
}

/** UnitField is the choice of where one service or resource of the workspace runs. */
function UnitField({ workspace, unit: u, localLabel, value, onChange }: UnitFieldProps) {
  return (
    <Field>
      <FieldLabel htmlFor={`set-${u.name}`}>Where {u.name} runs</FieldLabel>
      <RemoteChoice
        id={`set-${u.name}`}
        unit={u.name}
        remotes={u.remotes ?? []}
        declared={"attrs" in u ? u.attrs : undefined}
        current={remoteOf(workspace, u.name)}
        localLabel={localLabel}
        value={value}
        onChange={onChange}
        className="w-full"
      />
    </Field>
  )
}

/** Refused says why a change did not go through; unsaved marks the refusal that Apply anyway overrides. */
function Refused({ error, unsaved }: { error: Error; unsaved: boolean }) {
  return (
    <Alert variant="destructive">
      <AlertTitle>{unsaved ? "Unsaved work" : "Could not change it"}</AlertTitle>
      <AlertDescription>{error.message}</AlertDescription>
    </Alert>
  )
}
