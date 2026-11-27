// Samples stand in for data that has not arrived: skullet renders them unseen and draws the skeleton in their shape,
// so a page keeps its layout when the real data lands. They are shaped like typical data, never shown.
import type * as c from "./contract"

const services: c.ServiceState[] = ["booking", "customer", "frontend"].map((name, i) => ({
  name,
  repo: `${name}-service`,
  run: i === 2 ? "process" : "container",
  engine: "docker",
  status: "running",
  hostPort: 20_000 + i,
  framework: i === 2 ? "express" : "docker",
  publicUrl: i === 0 ? `http://${name}.workspace.localhost:7080` : undefined,
}))

/** sampleWorkspace is a workspace of three services and two resources. */
export const sampleWorkspace: c.Workspace = {
  id: "00000000",
  name: "workspace",
  slug: "workspace",
  template: "template",
  mode: "template",
  status: "up",
  services,
  resources: ["booking-db", "customer-db"].map((name, i) => ({
    name,
    kind: "postgres",
    isolation: "instance",
    status: "ready",
    hostPort: 20_010 + i,
  })),
  sources: services.map((s) => ({
    repo: s.repo,
    services: [s.name],
    ref: "develop",
    chosenBy: "default",
    location: "local",
    commit: "0000000000000000000000000000000000000000",
    owned: true,
  })),
}

export const sampleWorkspaces: c.Workspace[] = [sampleWorkspace, { ...sampleWorkspace, name: "workspace-b" }]

export const sampleTemplates: c.TemplateSummary[] = [
  {
    name: "template",
    dir: "~/.config/localspace/templates/template",
    defaultRef: "develop",
    repos: services.map((s) => s.repo),
    services: services.map((s) => ({
      name: s.name,
      repo: s.repo,
      run: s.run,
      framework: s.framework,
      port: 8080,
      expose: false,
      shared: false,
      shareable: false,
    })),
    resources: [{ name: "booking-db", kind: "postgres" }],
    problems: 0,
  },
]

export const sampleSecrets = ["stripe/test_key", "strapi/app_keys", "github/token"]

export const sampleHost: c.HostUsage = { cpus: 10, cpu: 12.5, memory: 24 << 30, memoryTotal: 48 << 30 }

export const sampleRuns: c.LogRun[] = [0, 1, 2].map((i) => ({
  id: `2026-01-01T00-0${String(i)}-00`,
  startedAt: "2026-01-01T00:00:00Z",
  endedAt: "2026-01-01T01:00:00Z",
  size: 24_576,
}))

export const sampleHistory: c.SourceHistory = {
  service: "service",
  source: { ...sampleWorkspace.sources[0], worktree: "~/.localspace/worktrees/workspace/booking-service" },
  unsaved: [],
  commits: [0, 1, 2, 3, 4].map((i) => ({
    sha: `${String(i)}000000000000000000000000000000000000000`,
    author: "Ada Lovelace",
    at: "2026-01-01T00:00:00Z",
    subject: "Change the way the service handles a request",
  })),
}

export const sampleEnv: c.EnvVar[] = ["DATABASE_URL", "PORT", "LOG_LEVEL", "API_KEY"].map((name, i) => ({
  name,
  value: i === 0 ? "postgres://postgres@booking-db:5432/booking" : "value",
  secret: i === 3,
}))

/** sampleLog is a run's log, a screenful of lines. */
export const sampleLog = Array.from({ length: 24 }, (_, i) => `line ${String(i)} of the run`).join("\n")

export const sampleReport: c.TemplateReport = {
  template: "template",
  file: "~/.config/localspace/templates/template/localspace.yaml",
  problems: [1, 2].map((i) => ({
    line: 10 * i,
    column: 5,
    path: "services.booking.env.DATABASE_URL",
    message: "the reference names nothing the template has",
  })),
}

const graphNode = (group: string, name: string, kind: string, framework: string, port: number): c.GraphNode => ({
  id: `${group}/${name}`,
  name,
  kind,
  framework,
  run: kind === "service" ? "container" : undefined,
  status: kind === "service" ? "running" : "ready",
  address: `127.0.0.1:${String(port)}`,
  public: name === "frontend" ? true : undefined,
  server: kind === "resource" ? { name: "postgres 16 · own instance" } : undefined,
})

/** sampleGraph is two workspaces of a frontend, a service and its database, behind the proxy. */
export const sampleGraph: c.Graph = {
  proxy: { name: "caddy", address: "*.localhost:7080 · :7443 https", status: "running" },
  groups: ["workspace-a", "workspace-b"].map((id, i) => ({
    id,
    name: id,
    kind: "workspace",
    status: "up",
    nodes: [
      graphNode(id, "frontend", "service", "express", 20_000 + i * 10),
      graphNode(id, "booking", "service", "docker", 20_001 + i * 10),
      graphNode(id, "booking-db", "resource", "postgres", 20_002 + i * 10),
    ],
  })),
  links: ["workspace-a", "workspace-b"].flatMap((id) => [
    { from: "proxy", to: `${id}/frontend` },
    { from: `${id}/frontend`, to: `${id}/booking` },
    { from: `${id}/booking`, to: `${id}/booking-db` },
  ]),
}
