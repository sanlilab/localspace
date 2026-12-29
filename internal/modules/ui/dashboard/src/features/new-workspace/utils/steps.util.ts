import type { Form } from "@/features/new-workspace/utils/form"
import type { Plan } from "@/features/new-workspace/utils/plan.types"
import { workspaceNames } from "@/features/new-workspace/utils/workspace-names.util"
import { andList } from "@/utils/names.util"

/** Step is a step of the form: its card's title, what it decides, and the fields Next checks before moving on. */
interface Step {
  title: string
  description: string
  fields: (keyof Form)[]
}

const resources: Step = {
  title: "Resources",
  description:
    "Where each resource keeps its data. Own instance runs a container of its own, fully apart. Database on a shared server gives the workspace its own database inside one server every workspace uses, lighter on memory. A resource can also run on a remote or at a URL, and then keeps no data here.",
  fields: [],
}

const ofTemplate: Step[] = [
  {
    title: "Workspace",
    description:
      "A workspace is a copy of a template with its own branches, ports and data, so it never steps on another one. Pick the template to copy and name the copy.",
    fields: ["template", "name", "context"],
  },
  {
    title: "Services",
    description:
      "Which services the workspace gets, and which code each runs. A service that you leave out can be added later. Pick one of its repo's branches, read from git, or type the path of a checkout to run it as it is; services of one repo share its branch. When another workspace already runs a service the template marks shareable on the same branch, you can share it instead. A service that the template gives a remote can also run elsewhere: on that remote, or at a URL you enter. Nothing starts or stops it there. An external part reaches the first source of the template that is available, or a workspace, remote or URL you pick.",
    fields: [],
  },
  resources,
  {
    title: "Start",
    description:
      "Overrides change a service's env for this workspace only; the template stays as it is. Starting right away runs lo up once the workspace is created.",
    fields: ["env"],
  },
]

/** stepsOf are the steps of the form for what it starts from; a profile has a name for each workspace it makes. */
export function stepsOf(from: Form["from"], plan: Plan | undefined, name: string): Step[] {
  if (from === "template") {
    return ofTemplate
  }

  const made = plan?.from === "profile" ? `${plan.profile.name}, for ${andList(workspaceNames(name, plan.parts))}.` : ""

  return [
    {
      title: "Workspace",
      description: "What it starts from, and what it is called.",
      fields: ["profile", "name"],
    },
    { title: "Services", description: made, fields: [] },
    resources,
    {
      title: "Start",
      description:
        "Overrides change a service's env for these workspaces only; the templates stay as they are. Starting right away runs lo up for all of them once they are created.",
      fields: ["env"],
    },
  ]
}
