// The dashboard's API: thin calls to `lo ui serve`, which answers with the JSON the CLI prints with --json.
import type * as c from "@/types/api"
import { decode } from "@/lib/decode"
import type { Preload } from "@/lib/preload.types"
import { sessionHeader, sessionSecret } from "@/lib/session.store"

/** Refusal is what the server says about a refusal besides its message: a question that the user can answer. */
interface Refusal {
  domains?: c.DomainsError
  needs?: c.NeedsError
  short?: c.StartNeed
  forceable?: boolean
}

/** ApiError is a refused request: the server's error code and message, as the CLI shows them. */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** domains is set when the refusal is a template's domains that this machine has not approved. */
  readonly domains: c.DomainsError | undefined
  /** needs is set when the refusal is services that an added one needs and the workspace does not have. */
  readonly needs: c.NeedsError | undefined
  /** short is set when the refusal is a start that the machine looks short of memory or disk for. */
  readonly short: c.StartNeed | undefined
  /**
   * forceable is a refusal that the same request with force overrides, such as unsaved work. Force skips every such
   * check at once, so a page offers it only after one of these, never after another conflict.
   */
  readonly forceable: boolean

  constructor(
    status: number,
    code: string,
    message: string,
    { domains, needs, short, forceable = false }: Refusal = {}
  ) {
    super(message)
    this.name = "ApiError"
    this.status = status
    this.code = code
    this.domains = domains
    this.needs = needs
    this.short = short
    this.forceable = forceable
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  const secret = sessionSecret()
  if (secret !== null) {
    headers[sessionHeader] = secret
  }

  if (body !== undefined) {
    headers["Content-Type"] = "application/json"
  }

  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })

  if (!res.ok) {
    let parsed: (Refusal & { error?: c.Error }) | null = null
    try {
      parsed = decode(await res.text())
    } catch {
      // Not the API's error body, such as a page from something else on the port; the status text says enough.
    }
    throw new ApiError(res.status, parsed?.error?.code ?? "", parsed?.error?.message ?? res.statusText, {
      domains: parsed?.domains,
      needs: parsed?.needs,
      short: parsed?.short,
      forceable: parsed?.forceable === true,
    })
  }

  return decode<T>(await res.text())
}

const enc = encodeURIComponent
const ws = (name: string) => `/api/workspaces/${enc(name)}`

export const api = {
  preload: (path: string) => request<Preload>("GET", `/api/preload?path=${encodeURIComponent(path)}`),
  session: (signIn: { token: string } | { code: string }) =>
    request<{ session: string }>("POST", "/api/session", signIn),

  workspaces: () => request<c.Workspace[]>("GET", "/api/workspaces"),
  workspace: (name: string) => request<c.Workspace>("GET", ws(name)),
  create: (r: c.NewRequest) => request<c.Workspace>("POST", "/api/workspaces", r),
  remove: (name: string, force: boolean) => request<c.Removal>("DELETE", `${ws(name)}?force=${String(force)}`),
  /**
   * up starts a workspace; without anyway, a start the machine looks short of memory or disk for is refused, and
   * without allowDomains, one whose template has domains this machine does not answer. deps answers for the services
   * that one it adds to the workspace needs.
   */
  up: (name: string, services: string[] = [], anyway = false, allowDomains = false, deps: c.Deps = "") =>
    request<c.UpResult>("POST", `${ws(name)}/up`, { services, anyway, allowDomains, deps }),
  /** down stops a workspace's services, all when none are named; force stops them although another workspace reads them. */
  down: (name: string, services: string[] = [], force = false) =>
    request<c.Workspace>("POST", `${ws(name)}/down`, { services, force }),
  set: (name: string, picks: Record<string, string>, force: boolean, attrs?: c.SetRequest["attrs"]) =>
    request<c.SetResult>("POST", `${ws(name)}/set`, { picks, attrs, force }),
  /** checkout forwards the template's ports and points its aliases to the workspace; hosts moves only the aliases. */
  checkout: (name: string, hosts = false) =>
    request<c.CheckoutResult>("POST", `${ws(name)}/checkout${hosts ? "?hosts=true" : ""}`),
  checkoutPlan: (name: string, hosts = false) =>
    request<c.CheckoutPlan>("GET", `${ws(name)}/checkout${hosts ? "?hosts=true" : ""}`),
  checkouts: () => request<c.Held>("GET", "/api/checkouts"),
  releaseCheckout: () => request<c.Held>("DELETE", "/api/checkouts"),
  reset: (name: string, resource: string) =>
    request<c.ResourceState>("POST", `${ws(name)}/resources/${enc(resource)}/reset`),
  dataSizes: (name: string) => request<c.DataSize[]>("GET", `${ws(name)}/data-sizes`),
  snapshots: (name: string) => request<c.Snapshot[]>("GET", `${ws(name)}/snapshots`),
  /** snapshot saves the data of the resources, all when none are named, under a name; the time when it is empty. */
  snapshot: (name: string, snapshot: string, resources: string[] = []) =>
    request<c.Snapshot>("POST", `${ws(name)}/snapshots`, { name: snapshot, resources }),
  removeSnapshot: (name: string, snapshot: string) =>
    request<Record<string, never>>("DELETE", `${ws(name)}/snapshots/${enc(snapshot)}`),
  /** restore puts a snapshot's data back, of all its resources when none are named. */
  restore: (name: string, snapshot: string, resources: string[] = []) =>
    request<c.Snapshot>("POST", `${ws(name)}/snapshots/${enc(snapshot)}/restore`, { resources }),
  env: (name: string, service: string, reveal: boolean) =>
    request<c.EnvVar[]>("GET", `${ws(name)}/services/${enc(service)}/env?reveal=${String(reveal)}`),
  editors: (name: string, service: string) =>
    request<c.Editor[]>("GET", `${ws(name)}/services/${enc(service)}/editors`),
  openIn: (name: string, service: string, editor: string) =>
    request<c.OpenedIn>("POST", `${ws(name)}/services/${enc(service)}/open?editor=${enc(editor)}`),
  logsURL: (name: string, units: string[], follow: boolean) => {
    const q = new URLSearchParams(units.map((u) => ["unit", u]))
    q.set("follow", String(follow))

    return `${ws(name)}/logs?${q.toString()}`
  },
  source: (name: string, service: string) =>
    request<c.SourceHistory>("GET", `${ws(name)}/services/${enc(service)}/source`),
  commit: (name: string, service: string, sha: string) =>
    request<c.CommitDetail>("GET", `${ws(name)}/services/${enc(service)}/commits/${enc(sha)}`),
  /** restartSome restarts these services in one down and one up; every unit of the workspace when none are named. */
  restartSome: (name: string, services: string[] = []) =>
    request<c.UpResult>(
      "POST",
      `${ws(name)}/restart?${new URLSearchParams(services.map((s) => ["service", s])).toString()}`
    ),
  runs: (name: string, unit: string) => request<c.LogRun[]>("GET", `${ws(name)}/units/${enc(unit)}/runs`),
  /** runURL is one kept run's log as plain text, to read or save. */
  runURL: (name: string, unit: string, id: string) => `${ws(name)}/units/${enc(unit)}/runs/${enc(id)}`,
  runText: async (name: string, unit: string, id: string) => {
    const res = await fetch(api.runURL(name, unit, id))
    if (!res.ok) {
      throw new ApiError(res.status, "", res.statusText)
    }

    return res.text()
  },
  removeRuns: (name: string, unit: string, id?: string) =>
    request<{ removed: number }>("DELETE", `${ws(name)}/units/${enc(unit)}/runs${id ? `/${enc(id)}` : ""}`),

  shared: () => request<c.SharedInstance[]>("GET", "/api/shared"),
  removeShared: (name: string, force: boolean) =>
    request<c.Removal>("DELETE", `/api/shared/${enc(name)}?force=${String(force)}`),
  graph: () => request<c.Graph>("GET", "/api/graph"),
  settings: () => request<c.Settings>("GET", "/api/settings"),
  saveProxy: (p: c.ProxyConfig) => request<c.Settings>("PUT", "/api/settings/proxy", p),
  /** addDomain makes the DNS server answer the names workspaces use under a domain; the resolver is set up apart. */
  addDomain: (name: string) => request<c.Settings>("PUT", `/api/settings/dns/domains/${enc(name)}`),
  setUsage: (u: c.UsageConfig) => request<c.Settings>("PUT", "/api/settings/usage", u),
  setNotify: (n: c.NotifyConfig) => request<c.Settings>("PUT", "/api/settings/notify", n),
  setContext: (x: c.ContextConfig) => request<c.Settings>("PUT", "/api/settings/context", x),
  setDirs: (d: c.DirsConfig) => request<c.Settings>("PUT", "/api/settings/dirs", d),
  setSupervisor: (s: c.SupervisorConfig) => request<c.Settings>("PUT", "/api/settings/supervisor", s),
  restartProxy: () => request<c.ProxyRestart>("POST", "/api/settings/proxy/restart"),
  about: (check: boolean) => request<c.About>("GET", `/api/about${check ? "?check=true" : ""}`),
  update: () => request<c.Update>("GET", "/api/update"),
  startUpdate: () => request<c.Update>("POST", "/api/update"),
  plugins: () => request<c.Plugin[]>("GET", "/api/plugins"),
  installPlugin: (r: c.PluginInstall) => request<c.Plugin>("POST", "/api/plugins", r),
  removePlugin: (name: string) => request<c.Plugin>("DELETE", `/api/plugins/${enc(name)}`),
  mcp: () => request<c.MCPInfo>("GET", "/api/mcp"),
  setMCP: (enabled: boolean) => request<c.MCPInfo>("PUT", "/api/mcp", { enabled }),

  templates: () => request<c.TemplateSummary[]>("GET", "/api/templates"),
  validate: (template: string) => request<c.TemplateReport>("GET", `/api/templates/${enc(template)}/validate`),
  branches: (template: string, match: string) =>
    request<c.RepoBranches[]>("GET", `/api/templates/${enc(template)}/branches?match=${enc(match)}`),

  profiles: () => request<c.Profile[]>("GET", "/api/profiles"),
  /** createFromProfile makes a workspace of each template of a profile; the name of r is their context. */
  createFromProfile: (profile: string, r: Omit<c.NewRequest, "template" | "services" | "deps" | "context">) =>
    request<c.Workspace[]>("POST", `/api/profiles/${enc(profile)}/workspaces`, r),
  /** upContext is up of every workspace of a development context. */
  upContext: (context: string, anyway: boolean, allowDomains: boolean) =>
    request<c.UpResult[]>("POST", `/api/contexts/${enc(context)}/up`, { anyway, allowDomains }),
  /** downContext is down of every workspace of a development context; force stops them although others read them. */
  downContext: (context: string, force: boolean) =>
    request<c.Workspace[]>("POST", `/api/contexts/${enc(context)}/down`, { force }),

  secrets: () => request<string[]>("GET", "/api/secrets"),
  setSecret: (path: string, value: string) =>
    request<{ path: string }>(
      "PUT",
      `/api/secrets/${path
        .split("/")
        .map((p) => enc(p))
        .join("/")}`,
      { value }
    ),
}

/** keys are the query keys; an event invalidates every key under workspaces, shared and graph. */
export const keys = {
  workspaces: ["workspaces"] as const,
  workspace: (name: string) => ["workspaces", name] as const,
  env: (name: string, service: string, reveal: boolean) => ["workspaces", name, "env", service, reveal] as const,
  shared: ["shared"] as const,
  // Not under "workspaces": measuring takes Docker a second or two, so live updates must not refetch it.
  dataSizes: (name: string) => ["data-sizes", name] as const,
  snapshots: (name: string) => ["workspaces", name, "snapshots"] as const,
  graph: ["graph"] as const,
  // A change of the proxy settings changes every public URL: saving it invalidates workspaces too.
  settings: ["settings"] as const,
  about: ["about"] as const,
  update: ["update"] as const,
  templates: ["templates"] as const,
  branches: (template: string, match: string) => ["templates", template, "branches", match] as const,
  profiles: ["profiles"] as const,
  source: (name: string, service: string) => ["workspaces", name, "source", service] as const,
  commit: (name: string, service: string, sha: string) => ["workspaces", name, "commit", service, sha] as const,
  runs: (name: string, unit: string) => ["workspaces", name, "runs", unit] as const,
  secrets: ["secrets"] as const,
  // Apps change outside the dashboard, so the list is not under workspaces and no event refreshes it.
  editors: (name: string, service: string) => ["editors", name, service] as const,
  // A plugin installed with the CLI shows when the list is read again, so no event refreshes it.
  plugins: ["plugins"] as const,
  // A plugin's tools join lo mcp's list, so installing or removing one refreshes it.
  mcp: ["mcp"] as const,
  // The ports checkout forwards and the aliases it points at a workspace; a checkout or a release in this dashboard
  // refreshes them.
  checkouts: ["checkouts"] as const,
  checkoutPlan: (name: string, hosts: boolean) => ["checkout-plan", name, hosts] as const,
}
