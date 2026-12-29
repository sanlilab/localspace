import type { Control } from "react-hook-form"

import { ExternalParts } from "@/features/new-workspace/components/external-parts"
import { ProfileServices } from "@/features/new-workspace/components/profile-services.block"
import { Sources } from "@/features/new-workspace/components/sources.block"
import { StepSection } from "@/features/new-workspace/components/step-section.block"
import { TemplateServices } from "@/features/new-workspace/components/template-services.block"
import type { Form } from "@/features/new-workspace/utils/form"
import type { Plan } from "@/features/new-workspace/utils/plan.types"
import type * as c from "@/types/api"

interface ServicesStepProps {
  plan: Plan
  branches: c.RepoBranches[]
  /** loading is true until the branches arrive. */
  loading: boolean
  control: Control<Form>
}

/**
 * ServicesStep shows the services that the workspaces get, which a template lets the user pick and a profile gives, and
 * then the code each of their repositories runs, a branch or a checkout on disk. Every service of a repository runs
 * from the repository's branch.
 */
export function ServicesStep({ plan, branches, loading, control }: ServicesStepProps) {
  return (
    <div className="flex flex-col gap-8">
      {plan.from === "template" ? (
        <StepSection
          title="Services"
          description="Which services the workspace gets, which share a copy, and where each runs."
        >
          <TemplateServices template={plan.template} sharable={plan.sharable} control={control} />
        </StepSection>
      ) : (
        <StepSection title="Services" description="The services in the profile, and the ones that those need.">
          <ProfileServices services={plan.services} templates={plan.parts.map((t) => t.name)} control={control} />
        </StepSection>
      )}
      <StepSection title="Sources" description="The branch of each repo. Services of one repo share it.">
        <Sources parts={plan.parts} branches={branches} loading={loading} control={control} />
      </StepSection>
      <ExternalParts parts={plan.parts} control={control} />
    </div>
  )
}
