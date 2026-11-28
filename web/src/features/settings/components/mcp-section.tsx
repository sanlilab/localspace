import { toast } from "sonner"
import { Skeleton } from "skullet/react"

import { useMCP, useSetMCP } from "@/features/settings/api/mcp"
import { Command } from "@/features/settings/components/machine-sections"
import { Section } from "@/features/settings/components/section"
import { sampleMCP } from "@/lib/samples"
import type * as c from "@/types/api"
import { Badge } from "@/components/ui/badge"
import { Field, FieldContent, FieldDescription, FieldLabel } from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"

/**
 * MCPSection is lo's MCP server: the switch that turns it on, how to register `lo mcp` in an agent's
 * client, and the tools it offers, lo's own and those plugins add.
 */
export function MCPSection() {
  const mcp = useMCP()

  return (
    <Skeleton data={mcp.data} sample={sampleMCP} label="Loading the MCP server">
      {(info) => (
        <div className="flex flex-col gap-6">
          <Section
            title="MCP server"
            description="Lets coding agents such as Claude Code, Codex and Cursor drive this machine's workspaces through lo mcp: create, start and stop them, read logs and env, and run commands in services."
          >
            <EnabledField enabled={info.enabled} />
          </Section>
          <Section
            title="Connect an agent"
            description="Register lo mcp once in the agent's client; it starts the server for each session. The path works even where the client does not get your shell's PATH."
          >
            <Clients command={info.command} />
          </Section>
          <Section
            title="Tools"
            description="What a session started now offers. A plugin installed later adds its tools to the next session."
          >
            <ToolList tools={info.tools} />
          </Section>
        </div>
      )}
    </Skeleton>
  )
}

/** EnabledField turns lo mcp on or off in config.yaml; off, running sessions refuse every call at once. */
function EnabledField({ enabled }: { enabled: boolean }) {
  const set = useSetMCP()

  return (
    <Field orientation="horizontal">
      <Switch
        id="mcp-enabled"
        checked={enabled}
        disabled={set.isPending}
        onCheckedChange={(on) => {
          set.mutate(on, {
            onSuccess: () => {
              toast.success(on ? "MCP server on" : "MCP server off")
            },
            onError: (error) => {
              toast.error(error.message)
            },
          })
        }}
      />
      <FieldContent>
        <FieldLabel htmlFor="mcp-enabled">Serve coding agents</FieldLabel>
        <FieldDescription>
          Off by default. Off, lo mcp does not start and sessions already running refuse every call. It never deletes
          unsaved work or shows secret values.
        </FieldDescription>
      </FieldContent>
    </Field>
  )
}

/** shell quotes a path for a POSIX shell when it needs it. */
function shell(path: string) {
  return /^[\w./-]+$/u.test(path) ? path : `'${path.replaceAll("'", `'\\''`)}'`
}

/** Clients are the commands, or the config, that register lo mcp in each agent's client. */
function Clients({ command }: { command: string }) {
  const json = JSON.stringify({ mcpServers: { localspace: { command, args: ["mcp"] } } }, null, 2)
  const omp = JSON.stringify({ mcpServers: { localspace: { type: "stdio", command, args: ["mcp"] } } }, null, 2)

  return (
    <Tabs defaultValue="omp">
      <TabsList>
        <TabsTrigger value="omp">OMP</TabsTrigger>
        <TabsTrigger value="claude">Claude Code</TabsTrigger>
        <TabsTrigger value="codex">Codex</TabsTrigger>
        <TabsTrigger value="json">Cursor and others</TabsTrigger>
      </TabsList>
      <TabsContent value="omp" className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">
          Add the localspace entry under mcpServers in ~/.omp/agent/mcp.json (.omp/mcp.json for one project only), then
          run /mcp reload in OMP; /mcp list shows it connected.
        </p>
        <Command text={omp} />
      </TabsContent>
      <TabsContent value="claude">
        <Command text={`claude mcp add --scope user localspace -- ${shell(command)} mcp`} />
      </TabsContent>
      <TabsContent value="codex">
        <Command text={`codex mcp add localspace -- ${shell(command)} mcp`} />
      </TabsContent>
      <TabsContent value="json" className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">
          In the client&apos;s MCP config, such as Cursor&apos;s ~/.cursor/mcp.json:
        </p>
        <Command text={json} />
      </TabsContent>
    </Tabs>
  )
}

function ToolList({ tools }: { tools: c.MCPTool[] }) {
  return (
    <ul className="flex flex-col divide-y">
      {tools.map((t) => (
        <li key={t.name} className="flex flex-col gap-1 py-2.5 first:pt-0 last:pb-0">
          <div className="flex items-center gap-2">
            <code className="font-mono text-sm font-medium">{t.name}</code>
            {t.plugin && (
              <Badge variant="outline" className="font-mono">
                plugin {t.plugin}
              </Badge>
            )}
          </div>
          <p className="text-sm text-muted-foreground">{t.description}</p>
        </li>
      ))}
    </ul>
  )
}
