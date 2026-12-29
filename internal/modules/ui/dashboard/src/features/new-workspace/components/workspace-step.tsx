import { LayersIcon, LayoutTemplateIcon } from "lucide-react"
import { Controller, useWatch, type Control } from "react-hook-form"

import { Segmented } from "@/components/segmented"
import { TextField } from "@/components/text-field"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { PickField } from "@/features/new-workspace/components/pick.field"
import type { Form } from "@/features/new-workspace/utils/form"
import type { Plan } from "@/features/new-workspace/utils/plan.types"
import { workspaceNames } from "@/features/new-workspace/utils/workspace-names.util"
import { andList, counted } from "@/utils/names.util"

const starts: { value: Form["from"]; label: React.ReactNode }[] = [
  {
    value: "template",
    label: (
      <>
        <LayoutTemplateIcon />
        Template
      </>
    ),
  },
  {
    value: "profile",
    label: (
      <>
        <LayersIcon />
        Profile
      </>
    ),
  },
]

interface WorkspaceStepProps {
  control: Control<Form>
  templates: string[]
  profiles: string[]
  loading: boolean
  /** plan is what the form makes now; undefined until a template or a profile is picked. */
  plan: Plan | undefined
}

/** WorkspaceStep holds lo new's arguments: the template or the profile, the name and the branch word. */
export function WorkspaceStep({ control, templates, profiles, loading, plan }: WorkspaceStepProps) {
  const from = useWatch({ control, name: "from" })

  return (
    <FieldGroup className="max-w-xl">
      {/* Without a profile a template is the only start. */}
      {(profiles.length > 0 || from === "profile") && (
        <Controller
          control={control}
          name="from"
          render={({ field }) => (
            <Field>
              <FieldLabel>Start from</FieldLabel>
              <Segmented aria-label="Start from" value={field.value} options={starts} onValueChange={field.onChange} />
              <FieldDescription>
                A template gives one workspace. A profile gives one for each of its templates.
              </FieldDescription>
            </Field>
          )}
        />
      )}
      {from === "template" ? (
        <TemplateFields control={control} templates={templates} loading={loading} />
      ) : (
        <ProfileFields control={control} profiles={profiles} loading={loading} plan={plan} />
      )}
    </FieldGroup>
  )
}

const matchHelp =
  "One word for a feature that spans repos: each repo takes its only branch whose name contains it, and the others stay on the default."

function TemplateFields({
  control,
  templates,
  loading,
}: Pick<WorkspaceStepProps, "control" | "templates" | "loading">) {
  return (
    <>
      <PickField
        control={control}
        name="template"
        label="Template"
        placeholder={loading ? "Loading templates" : "Pick a template"}
        options={templates}
        description="The services, resources and defaults the workspace copies."
      />
      <TextField
        control={control}
        name="name"
        label="Name"
        placeholder="shop-a"
        description="Used in URLs and container names; letters, digits, dots and dashes."
      />
      <TextField
        control={control}
        name="match"
        label="Match branches"
        placeholder="checkout-redesign"
        description={`${matchHelp} The next step shows what each service takes.`}
      />
      <TextField
        control={control}
        name="context"
        label="Context"
        placeholder="ABC-123"
        description="A ticket key or another name that pairs this workspace with the workspaces of related repos. Empty uses the match word."
      />
    </>
  )
}

function ProfileFields({
  control,
  profiles,
  loading,
  plan,
}: Pick<WorkspaceStepProps, "control" | "profiles" | "loading" | "plan">) {
  const typed = useWatch({ control, name: "name" })
  const parts = plan?.parts ?? []
  const name = typed === "" ? "shop-a" : typed
  const names = andList(workspaceNames(name, parts))
  const together = parts.length > 1 ? "together in" : "in"

  return (
    <>
      <PickField
        control={control}
        name="profile"
        label="Profile"
        placeholder={loading ? "Loading profiles" : "Pick a profile"}
        options={profiles}
        description={
          parts.length === 0
            ? "The services that list the profile in their template."
            : `${counted(parts.flatMap((t) => t.services).length, "service")} from ${andList(parts.map((t) => t.name))}.`
        }
      />
      <TextField
        control={control}
        name="name"
        label="Name"
        placeholder="shop-a"
        description={
          parts.length === 0
            ? "The context of the workspaces, and the start of their names."
            : `Makes ${names}, ${together} the context ${name}.`
        }
      />
      <TextField
        control={control}
        name="match"
        label="Match branches"
        placeholder="checkout-redesign"
        description={`${matchHelp} The next step shows what each service takes.`}
      />
    </>
  )
}
