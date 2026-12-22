import { zodResolver } from "@hookform/resolvers/zod"
import { useNavigate } from "@tanstack/react-router"
import { ArrowLeftIcon, ArrowRightIcon } from "lucide-react"
import { useDeferredValue, useState } from "react"
import { useForm, useWatch } from "react-hook-form"
import { toast } from "sonner"

import { useSharedInstances, useWorkspaces } from "@/api/workspaces"
import { useTemplates } from "@/api/templates"
import { useBranches, useCreateWorkspace } from "@/features/new-workspace/api/create-workspace"
import type * as c from "@/types/api"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"
import { Spinner } from "@/components/ui/spinner"
import { request, schema, type Form } from "@/features/new-workspace/utils/form"
import { only } from "@/features/new-workspace/utils/selection"
import { sharable } from "@/features/new-workspace/utils/sharing"
import { Stepper } from "@/features/new-workspace/components/stepper"
import { ResourcesStep } from "@/features/new-workspace/components/resources-step"
import { ServicesStep } from "@/features/new-workspace/components/services-step"
import { StartStep } from "@/features/new-workspace/components/start-step"
import { WorkspaceStep } from "@/features/new-workspace/components/workspace-step"

/** The form's steps: each card's title, what it decides, and the fields Next checks before moving on. */
const steps: { title: string; description: string; fields: (keyof Form)[] }[] = [
  {
    title: "Workspace",
    description:
      "A workspace is a copy of a template with its own branches, ports and data, so it never steps on another one. Pick the template to copy and name the copy.",
    fields: ["template", "name"],
  },
  {
    title: "Services",
    description:
      "Which services the workspace gets, and which code each runs. A service that you leave out can be added later. Pick one of its repo's branches, read from git, or type the path of a checkout to run it as it is; services of one repo share its branch. When another workspace already runs a service the template marks shareable on the same branch, you can share it instead. A service that the template gives a remote can also run elsewhere: on that remote, or at a URL you enter. Nothing starts or stops it there. An external part reaches the first source of the template that is available, or a workspace, remote or URL you pick.",
    fields: [],
  },
  {
    title: "Resources",
    description:
      "Where each resource keeps its data. Own instance runs a container of its own, fully apart. Database on a shared server gives the workspace its own database inside one server every workspace uses, lighter on memory. A resource can also run on a remote or at a URL, and then keeps no data here.",
    fields: [],
  },
  {
    title: "Start",
    description:
      "Overrides change a service's env for this workspace only; the template stays as it is. Starting right away runs lo up once the workspace is created.",
    fields: ["env"],
  },
]

/** defaults are the form's values before anything is typed: the preselected template, and nothing else. */
function defaults(template: string | undefined): Form {
  return {
    template: template ?? "",
    name: "",
    match: "",
    context: "",
    omit: [],
    picks: {},
    isolation: {},
    shared: {},
    remote: {},
    external: {},
    env: "",
    start: true,
  }
}

/**
 * NewWorkspacePage is `lo new` as steps: the workspace, its services, its resources, then env and start. template
 * preselects a template, as a template's New workspace button does.
 */
export function NewWorkspacePage({ template: preselected }: { template?: string }) {
  const navigate = useNavigate()
  const [step, setStep] = useState(0)
  const templates = useTemplates()
  const usable = (templates.data ?? []).filter((t) => t.problems === 0)

  const form = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: defaults(preselected),
  })
  const [chosen, match, picks, omit] = useWatch({ control: form.control, name: ["template", "match", "picks", "omit"] })
  const template = usable.find((t) => t.name === chosen)
  // selected is the template with only the services the workspace gets.
  const selected = template && only(template, omit)
  const none = selected?.services.length === 0 && template?.services.length !== 0
  const services = useServices(template, match, picks)

  const create = useCreateWorkspace()

  const last = step === steps.length - 1
  const next = async () => {
    if (await form.trigger(steps[step].fields)) {
      setStep(step + 1)
    }
  }

  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        e.preventDefault()
        if (last) {
          void form.handleSubmit((f) => {
            if (template === undefined) {
              form.setError("template", { message: "Pick a template" })

              return
            }

            create.mutate(
              {
                request: request(
                  f,
                  template,
                  services.sharable.map((o) => o.service.name)
                ),
                start: f.start,
              },
              {
                onSuccess: (created) => {
                  // Declining the template's domains creates nothing.
                  if (created === null) {
                    return
                  }

                  const { workspace: w, started } = created
                  toast.success(
                    started
                      ? `${w.name} is up`
                      : f.start
                        ? `${w.name} was created but not started`
                        : `${w.name} created`
                  )
                  void navigate({ to: "/workspaces/$name", params: { name: w.name } })
                },
              }
            )
          })(e)
        } else {
          void next()
        }
      }}
    >
      <div className="flex flex-col gap-1">
        <h1 className="font-heading text-2xl font-semibold">New workspace</h1>
        <p className="text-sm text-muted-foreground">
          The same as <code>lo new</code>: nothing starts until you say so, and every choice can be changed later with{" "}
          <code>lo set</code>.
        </p>
      </div>
      <Stepper steps={steps.map((s) => s.title)} current={step} onStep={setStep} />
      <Card>
        <CardHeader>
          <CardTitle>{steps[step].title}</CardTitle>
          <CardDescription className="leading-relaxed">{steps[step].description}</CardDescription>
        </CardHeader>
        <CardContent>
          {step === 0 && <WorkspaceStep control={form.control} templates={usable} loading={templates.isPending} />}
          {step === 1 && template && <ServicesStep template={template} {...services} control={form.control} />}
          {step === 2 && selected && <ResourcesStep template={selected} control={form.control} />}
          {step === 3 && <StartStep control={form.control} />}
        </CardContent>
        <CardFooter className="justify-between border-t">
          <Button
            type="button"
            variant="outline"
            disabled={step === 0}
            onClick={() => {
              setStep(step - 1)
            }}
          >
            <ArrowLeftIcon data-icon="inline-start" />
            Back
          </Button>
          <Button type="submit" disabled={create.isPending || (step > 0 && none)}>
            {create.isPending && <Spinner data-icon="inline-start" />}
            {last ? (create.isPending ? "Creating" : "Create workspace") : "Next"}
            {!last && <ArrowRightIcon data-icon="inline-end" />}
          </Button>
        </CardFooter>
      </Card>
      {create.error && (
        <Alert variant="destructive">
          <AlertTitle>Could not create the workspace</AlertTitle>
          <AlertDescription>{create.error.message}</AlertDescription>
        </Alert>
      )}
    </form>
  )
}

/**
 * useServices reads the template's branches for the match word and works out which services the picked branches let
 * the workspace share.
 */
function useServices(template: c.TemplateSummary | undefined, match: string, picks: Form["picks"]) {
  const workspaces = useWorkspaces()
  const shared = useSharedInstances()
  // The branches follow the match word as it is typed, a step behind so typing stays quick.
  const word = useDeferredValue(match.trim())
  const branches = useBranches(template?.name, word)

  // The branch each repo takes: the one picked, else what an empty choice takes.
  const refs = Object.fromEntries(
    (branches.data ?? []).map((b) => {
      const picked = picks[b.repo]?.trim() ?? ""

      return [b.repo, picked === "" ? b.default : picked]
    })
  )
  const offers = template ? sharable(template, refs, workspaces.data ?? [], shared.data ?? []) : []

  // Named as ServicesStep takes them.
  return { branches: branches.data ?? [], loading: branches.isPending, sharable: offers }
}
