// Samples stand in for data that has not arrived: skullet renders them unseen and draws the skeleton in their shape,
// so a page keeps its layout when the real data lands. They are shaped like typical data, never shown.
import type * as c from "@/types/api"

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

/** remoteStaging is where the sample's remote service, resource and external remote answer. */
const remoteStaging = (name: string, url: string, attrs?: Record<string, string>): c.RemoteUnit => ({
  name,
  url,
  status: "reachable",
  attrs,
})

/**
 * sampleWorkspace is a workspace of three services and two resources that run here, a service and a resource that run
 * on a remote, and a remote with no local counterpart.
 */
export const sampleWorkspace: c.Workspace = {
  id: "00000000",
  name: "workspace",
  slug: "workspace",
  template: "template",
  mode: "template",
  status: "up",
  services: [
    ...services,
    {
      name: "payment",
      repo: "payment-service",
      run: "container",
      engine: "docker",
      status: "reachable",
      remote: remoteStaging("staging", "https://payment.staging.example.com", { api_key: "********" }),
    },
  ],
  resources: [
    ...["booking-db", "customer-db"].map((name, i) => ({
      name,
      kind: "postgres",
      isolation: "instance" as const,
      status: "ready",
      hostPort: 20_010 + i,
    })),
    {
      name: "audit-db",
      kind: "postgres",
      isolation: "instance" as const,
      status: "remote",
      remote: { url: "postgres://audit:********@db.staging.example.com/audit", status: "remote" },
    },
  ],
  external: [remoteStaging("stripe", "https://api.stripe.com", { key: "********" })],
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

export const sampleWorkspaces: c.Workspace[] = [
  sampleWorkspace,
  { ...sampleWorkspace, id: "00000001", name: "workspace-b" },
]

export const sampleTemplates: c.TemplateSummary[] = [
  {
    name: "template",
    dir: "~/.localspace/templates/template",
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
      remotes: s.name === "booking" ? [{ name: "staging", url: "https://booking.staging.example.com" }] : undefined,
    })),
    external: [{ name: "stripe", url: "https://api.stripe.com", usedBy: ["booking"] }],
    resources: [
      {
        name: "booking-db",
        kind: "postgres",
        usedBy: ["booking"],
        isolation: "instance",
        shareable: true,
        shared: false,
        remotes: [{ name: "staging", url: "postgres://booking:********@db.staging.example.com/booking" }],
      },
    ],
    problems: 0,
  },
]

export const sampleSecrets = ["stripe/test_key", "strapi/app_keys", "github/token"]

export const samplePlugins: c.Plugin[] = ["pm2", "podman"].map((name) => ({
  name,
  path: `~/.localspace/plugins/lo-plugin-${name}`,
  provides: [`engine.${name}`],
  commands: [],
  protocol: 1,
  usedBy: [],
}))

export const sampleMCP: c.MCPInfo = {
  enabled: false,
  command: "/usr/local/bin/lo",
  tools: ["workspaces", "up", "down", "logs", "exec"].map((name) => ({
    name,
    description: "What the tool does and when an agent calls it.",
  })),
}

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
  file: "~/.localspace/templates/template/localspace.yaml",
  problems: [1, 2].map((i) => ({
    line: 10 * i,
    column: 5,
    path: "services.booking.env.DATABASE_URL",
    message: "the reference names nothing the template has",
  })),
}

/** sampleSettings are the default proxy settings. */
export const sampleSettings: c.Settings = {
  proxy: {
    provider: "caddy",
    httpPort: 7080,
    httpsPort: 7443,
    address: "domain",
    domain: "lo",
    host: "{service}.{workspace}",
    https: false,
    ip: "loopback",
    dnsPort: 7053,
  },
  dns: { needed: true, domain: "lo", port: 7053, running: true, resolver: true, setup: "", domains: [] },
  example: "http://booking.shop-a.lo:7080",
  usage: { record: true },
  notify: { enabled: true },
  context: { pattern: "" },
  dirs: { repos: "", worktrees: "", templates: {} },
  supervisor: { supported: true, installed: false, running: true },
}
