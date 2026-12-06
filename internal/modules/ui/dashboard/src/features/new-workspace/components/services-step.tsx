import { HomeIcon, InfoIcon, SearchXIcon } from "lucide-react"
import { useState } from "react"
import { Controller, useWatch, type Control } from "react-hook-form"
import { Skeleton } from "skullet/react"

import type * as c from "@/types/api"
import { BranchPicker } from "@/features/new-workspace/components/branch-picker"
import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { Toolbar, type FacetMenu } from "@/components/data-table/toolbar"
import { EmptyState } from "@/components/empty-state"
import { RepoAvatar } from "@/components/repo-avatar"
import { Button } from "@/components/ui/button"
import { UnitCell } from "@/components/unit-cell"
import { FieldError } from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { ExternalParts } from "@/features/new-workspace/components/external-parts"
import { UnitRemote } from "@/features/new-workspace/components/unit-remote"
import { runsHere, type Form } from "@/features/new-workspace/utils/form"
import { shareNotice, shareSummary, type Sharable } from "@/features/new-workspace/utils/sharing"

interface ServicesStepProps {
  template: c.TemplateSummary
  branches: c.RepoBranches[]
  /** loading is true until the branches arrive; the pickers and avatars that need them show skeletons meanwhile. */
  loading: boolean
  sharable: Sharable[]
  control: Control<Form>
}

/**
 * ServicesStep picks the code each repository runs, a branch or a checkout on disk, and then, for each service,
 * whether it shares a copy another workspace runs and where it runs. Every service of a repository runs from the
 * repository's branch.
 */
export function ServicesStep({ template, branches, loading, sharable, control }: ServicesStepProps) {
  return (
    <div className="flex flex-col gap-8">
      <section className="flex flex-col gap-3">
        <StepHeading title="Sources">The branch of each repo. Services of one repo share it.</StepHeading>
        <Sources template={template} branches={branches} loading={loading} control={control} />
      </section>
      <section className="flex flex-col gap-3">
        <StepHeading title="Services">Which services share a copy, and where each runs.</StepHeading>
        <Services template={template} sharable={sharable} control={control} />
      </section>
      <ExternalParts template={template} control={control} />
    </div>
  )
}

function StepHeading({ title, children }: { title: string; children: string }) {
  return (
    <div className="flex flex-wrap items-baseline gap-x-2">
      <h3 className="text-sm font-medium">{title}</h3>
      <p className="text-sm text-muted-foreground">{children}</p>
    </div>
  )
}

type SourcesProps = Pick<ServicesStepProps, "template" | "branches" | "loading" | "control">

/** Sources is a row for each repository of the template: the branch its services run from. */
function Sources({ template, branches, loading, control }: SourcesProps) {
  const paged = usePaged(template.repos)

  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Repo</TableHead>
            <TableHead>Branch</TableHead>
            <TableHead>Services</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((name) => {
            const repo = branches.find((b) => b.repo === name)

            return (
              <TableRow key={name} className="hover:bg-transparent">
                <TableCell>
                  <label htmlFor={`pick-${name}`} className="flex items-center gap-2">
                    <Skeleton loading={loading} label={`Loading ${name}`}>
                      <RepoAvatar remote={repo?.remote} name={name} />
                    </Skeleton>
                    <span className="text-sm font-medium">{name}</span>
                  </label>
                </TableCell>
                <TableCell className="w-80">
                  <Skeleton loading={loading} label={`Loading the branches of ${name}`}>
                    <Controller
                      control={control}
                      name={`picks.${name}`}
                      render={({ field }) => (
                        <BranchPicker
                          id={`pick-${name}`}
                          value={field.value ?? ""}
                          onChange={field.onChange}
                          branches={repo?.branches ?? []}
                          fallback={repo === undefined || repo.default === "" ? template.defaultRef : repo.default}
                        />
                      )}
                    />
                  </Skeleton>
                  {repo?.problem && <FieldError>{repo.problem}</FieldError>}
                </TableCell>
                <TableCell className="text-muted-foreground tabular-nums">
                  {template.services.filter((s) => s.repo === name).length}
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="repos" className="px-2" />
    </>
  )
}

type ServicesProps = Pick<ServicesStepProps, "template" | "sharable" | "control">

/**
 * Services is a row for each service of the template, which a search and the repo narrow. A choice made on one page
 * stays when another page shows: the form holds it.
 */
function Services({ template, sharable, control }: ServicesProps) {
  const remote = useWatch({ control, name: "remote" })
  const [query, setQuery] = useState("")
  const [repo, setRepo] = useState<string>()

  const found = template.services.filter(
    (s) => s.name.toLowerCase().includes(query.toLowerCase()) && (repo === undefined || s.repo === repo)
  )
  const paged = usePaged(found)
  const filtered = query !== "" || repo !== undefined
  const clear = () => {
    setQuery("")
    setRepo(undefined)
  }
  const repoMenu: FacetMenu = {
    id: "repo",
    label: "Repo",
    all: "All repos",
    options: template.repos,
    value: repo,
    onChange: setRepo,
  }

  return (
    <>
      {/* The toolbar keeps a card's padding at its sides, which this table, inside the card's own, does not need. */}
      <div className="-mx-(--card-spacing)">
        <Toolbar
          placeholder="Search services"
          query={query}
          onQuery={setQuery}
          facets={template.repos.length > 1 ? [repoMenu] : []}
          filtered={filtered}
          onClear={clear}
        />
      </div>
      {found.length === 0 ? (
        <EmptyState icon={SearchXIcon} title="No services match">
          <Button variant="outline" size="sm" className="mt-3" onClick={clear}>
            Clear filters
          </Button>
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Service</TableHead>
              <TableHead>Repo</TableHead>
              <TableHead>Sharing</TableHead>
              <TableHead>Runs</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {paged.rows.map((s) => (
              <TableRow key={s.name} className="hover:bg-transparent">
                <TableCell className="align-top">
                  <UnitCell framework={s.framework} run={s.run} name={s.name} />
                </TableCell>
                <TableCell className="align-top text-muted-foreground">{s.repo}</TableCell>
                <TableCell className="align-top">
                  <ShareCell
                    service={s}
                    offer={sharable.find((o) => o.service.name === s.name)}
                    control={control}
                    elsewhere={!runsHere({ remote }, s.name, s.defaultRemote)}
                  />
                </TableCell>
                <TableCell className="align-top">
                  <Runs service={s} control={control} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Pager {...paged.pager} noun="services" className="px-2" />
    </>
  )
}

/**
 * Runs is where a service runs. A service that its template gives no remote runs here, and gets no choice; a URL for
 * it is entered later, with `lo set` or Set on its page.
 */
function Runs({ service: s, control }: { service: c.TemplateService; control: Control<Form> }) {
  if ((s.remotes ?? []).length === 0) {
    return (
      <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
        <HomeIcon className="size-4" />
        Local
      </span>
    )
  }

  return <UnitRemote control={control} unit={s} declared={s.attrs} />
}

interface ShareCellProps {
  service: c.TemplateService
  offer: Sharable | undefined
  control: Control<Form>
  /** elsewhere says the service runs on a remote, which nothing here shares. */
  elsewhere: boolean
}

/** ShareCell offers to share a service another workspace runs on the picked branch; the rest get their own copy. */
function ShareCell({ service: s, offer, control, elsewhere }: ShareCellProps) {
  if (elsewhere) {
    return <span className="text-sm text-muted-foreground">Runs elsewhere</span>
  }

  if (offer === undefined) {
    return <span className="text-sm text-muted-foreground">Own copy</span>
  }

  return (
    <Controller
      control={control}
      name={`shared.${s.name}`}
      render={({ field }) => (
        <div className="flex items-center gap-2.5">
          <Switch
            id={`shared-${s.name}`}
            checked={field.value ?? s.shared}
            onCheckedChange={(v) => {
              field.onChange(v)
            }}
          />
          <div className="min-w-0">
            <label htmlFor={`shared-${s.name}`} className="flex items-center gap-1 text-sm font-medium">
              Share
              <Tooltip>
                <TooltipTrigger asChild>
                  <InfoIcon className="size-3.5 text-muted-foreground" />
                </TooltipTrigger>
                <TooltipContent className="max-w-xs">{shareNotice(offer)}</TooltipContent>
              </Tooltip>
            </label>
            <div className="text-xs text-muted-foreground">{shareSummary(offer)}</div>
          </div>
        </div>
      )}
    />
  )
}
