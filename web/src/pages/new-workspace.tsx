import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { getRouteApi, useNavigate } from "@tanstack/react-router"
import { useDeferredValue } from "react"
import { useForm, useWatch } from "react-hook-form"
import { toast } from "sonner"

import { api, keys } from "@/api/client"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { ExtrasCard, IsolationCard, SharedCard, SourcesCard, WorkspaceCard } from "@/pages/new-workspace/cards"
import { request, schema, type Form } from "@/pages/new-workspace/form"
import { sharable } from "@/pages/new-workspace/sharing"

const route = getRouteApi("/new")

/** NewWorkspacePage is `lo new` as a form: one card per decision, each saying what it changes. */
export function NewWorkspacePage() {
  const search = route.useSearch()
  const navigate = useNavigate()
  const client = useQueryClient()
  const templates = useQuery({ queryKey: keys.templates, queryFn: api.templates })
  const workspaces = useQuery({ queryKey: keys.workspaces, queryFn: api.workspaces })
  const shared = useQuery({ queryKey: keys.shared, queryFn: api.shared })
  const usable = (templates.data ?? []).filter((t) => t.problems === 0)

  const form = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: {
      template: search.template ?? "",
      name: "",
      match: "",
      picks: {},
      isolation: {},
      shared: {},
      env: "",
      start: true,
    },
  })
  const [chosen, match, picks] = useWatch({ control: form.control, name: ["template", "match", "picks"] })
  const template = usable.find((t) => t.name === chosen)
  // The branches follow the match word as it is typed, a step behind so typing stays quick.
  const word = useDeferredValue(match.trim())
  const branches = useQuery({
    queryKey: keys.branches(chosen, word),
    queryFn: () => api.branches(chosen, word),
    enabled: template !== undefined,
    placeholderData: (previous) => previous,
  })

  // The branch each repo takes: the one picked, else what an empty choice takes.
  const refs = Object.fromEntries(
    (branches.data ?? []).map((b) => {
      const picked = picks[b.repo]?.trim() ?? ""

      return [b.repo, picked === "" ? b.default : picked]
    })
  )
  const offers = template ? sharable(template, refs, workspaces.data ?? [], shared.data ?? []) : []

  const create = useMutation({
    mutationFn: async (f: Form) => {
      if (template === undefined) {
        throw new Error("Pick a template")
      }

      const w = await api.create(request(f, template))
      if (f.start) {
        await api.up(w.name)
      }

      return w
    },
    onSuccess: (w, f) => {
      toast.success(f.start ? `${w.name} is up` : `${w.name} created`)
      void navigate({ to: "/workspaces/$name", params: { name: w.name } })
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.workspaces })
    },
  })

  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        void form.handleSubmit((f) => {
          create.mutate(f)
        })(e)
      }}
    >
      <div className="flex flex-col gap-1">
        <h1 className="font-heading text-2xl font-semibold">New workspace</h1>
        <p className="text-sm text-muted-foreground">
          The same as <code>lo new</code>: nothing starts until you say so, and every choice can be changed later with{" "}
          <code>lo set</code>.
        </p>
      </div>
      <div className="grid items-start gap-6 lg:grid-cols-2">
        <div className="flex flex-col gap-6">
          <WorkspaceCard control={form.control} templates={usable} loading={templates.isPending} />
          {template && <SourcesCard template={template} branches={branches.data ?? []} control={form.control} />}
        </div>
        <div className="flex flex-col gap-6">
          {template && <SharedCard sharable={offers} control={form.control} />}
          {template && template.resources.length > 0 && <IsolationCard template={template} control={form.control} />}
          <ExtrasCard control={form.control} />
        </div>
      </div>
      {create.error && (
        <Alert variant="destructive">
          <AlertTitle>Could not create the workspace</AlertTitle>
          <AlertDescription>{create.error.message}</AlertDescription>
        </Alert>
      )}
      <div className="flex justify-end">
        <Button type="submit" size="lg" disabled={create.isPending}>
          {create.isPending && <Spinner data-icon="inline-start" />}
          {create.isPending ? "Creating" : "Create workspace"}
        </Button>
      </div>
    </form>
  )
}
