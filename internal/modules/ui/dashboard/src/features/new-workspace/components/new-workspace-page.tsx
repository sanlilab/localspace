import { zodResolver } from "@hookform/resolvers/zod"
import { ArrowLeftIcon, ArrowRightIcon } from "lucide-react"
import { useState } from "react"
import { useForm, useWatch } from "react-hook-form"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"
import { Spinner } from "@/components/ui/spinner"
import { usePlan } from "@/features/new-workspace/api/plan.hook"
import { useSubmit } from "@/features/new-workspace/api/submit.hook"
import { ResourcesStep } from "@/features/new-workspace/components/resources-step"
import { ServicesStep } from "@/features/new-workspace/components/services-step"
import { StartStep } from "@/features/new-workspace/components/start-step"
import { Stepper } from "@/features/new-workspace/components/stepper"
import { WorkspaceStep } from "@/features/new-workspace/components/workspace-step"
import { schema, type Form } from "@/features/new-workspace/utils/form"
import { stepsOf } from "@/features/new-workspace/utils/steps.util"

/** defaults are the form's values before anything is typed: the preselected template or profile, and nothing else. */
function defaults(template: string | undefined, profile: string | undefined): Form {
  return {
    from: profile === undefined ? "template" : "profile",
    template: template ?? "",
    profile: profile ?? "",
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

interface NewWorkspacePageProps {
  /** template and profile preselect one, as its New workspace button does. */
  template?: string
  profile?: string
}

/** NewWorkspacePage is `lo new` as steps: the workspace, its services, its resources, then env and start. */
export function NewWorkspacePage({ template, profile }: NewWorkspacePageProps) {
  const [step, setStep] = useState(0)
  const form = useForm<Form>({ resolver: zodResolver(schema), defaultValues: defaults(template, profile) })
  const { control } = form
  const { plan, ...offers } = usePlan(control)
  const { submit, pending, error } = useSubmit()

  const [from, name] = useWatch({ control, name: ["from", "name"] })
  const steps = stepsOf(from, plan, name)
  const several = (plan?.parts.length ?? 0) > 1
  const none = plan?.parts.every((t) => t.services.length === 0) === true
  const last = step === steps.length - 1

  const next = async () => {
    if (!(await form.trigger(steps[step].fields))) {
      return
    }

    // The one in the address can be gone, or have problems.
    if (plan === undefined) {
      form.setError(from, { message: `Pick a ${from}` })

      return
    }

    setStep(step + 1)
  }

  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        e.preventDefault()
        if (last && plan !== undefined) {
          void form.handleSubmit((f) => {
            submit(f, plan)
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
      {step === 0 && offers.profilesError && (
        <Alert variant="destructive">
          <AlertTitle>Could not read the profiles</AlertTitle>
          <AlertDescription>{offers.profilesError.message}</AlertDescription>
        </Alert>
      )}
      <Stepper steps={steps.map((s) => s.title)} current={step} onStep={setStep} />
      <Card>
        <CardHeader>
          <CardTitle>{steps[step].title}</CardTitle>
          <CardDescription className="leading-relaxed">{steps[step].description}</CardDescription>
        </CardHeader>
        <CardContent>
          {step === 0 && (
            <WorkspaceStep
              control={control}
              templates={offers.templates.map((t) => t.name)}
              profiles={offers.profiles.map((p) => p.name)}
              loading={offers.loading}
              plan={plan}
            />
          )}
          {step === 1 && plan && (
            <ServicesStep plan={plan} branches={offers.branches} loading={offers.branchesLoading} control={control} />
          )}
          {step === 2 && plan && <ResourcesStep parts={plan.parts} control={control} />}
          {step === 3 && <StartStep control={control} several={several} />}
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
          <Button type="submit" disabled={pending || (step > 0 && none)}>
            {pending && <Spinner data-icon="inline-start" />}
            {last ? (pending ? "Creating" : several ? "Create workspaces" : "Create workspace") : "Next"}
            {!last && <ArrowRightIcon data-icon="inline-end" />}
          </Button>
        </CardFooter>
      </Card>
      {error && (
        <Alert variant="destructive">
          <AlertTitle>Could not create the workspace{several && "s"}</AlertTitle>
          <AlertDescription>{error.message}</AlertDescription>
        </Alert>
      )}
    </form>
  )
}
