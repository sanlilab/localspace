import { zodResolver } from "@hookform/resolvers/zod"
import { PuzzleIcon, Trash2Icon, TriangleAlertIcon } from "lucide-react"
import { useForm } from "react-hook-form"
import { Skeleton } from "skullet/react"
import { z } from "zod"

import { useInstallPlugin, usePlugins, useRemovePlugin } from "@/features/settings/api/plugins"
import { Confirm } from "@/components/confirm-dialog"
import { samplePlugins } from "@/lib/samples"
import { toasts } from "@/lib/toasts"
import type * as c from "@/types/api"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { EmptyState } from "@/components/empty-state"
import { TextField } from "@/components/text-field"
import { FieldGroup } from "@/components/ui/field"
import { BusyIcon } from "@/components/ui/spinner"
import { Section } from "@/features/settings/components/section"

/**
 * PluginsSection is `lo plugin ls`, `lo plugin install` and `lo plugin rm`: what each installed plugin provides and
 * the commands it adds, why lo does not use one, a form that installs one, and a confirmed removal. A plugin is chosen
 * where it is used (config.yaml's engines, a template's kind), not here.
 */
export function PluginsSection() {
  const plugins = usePlugins()

  return (
    <div className="flex flex-col gap-6">
      <Section
        title="Plugins"
        description="Engines, resource kinds, secret stores, proxies, commands and MCP tools added to lo, in ~/.localspace/plugins. Plugins are experimental: the plugin protocol can change between releases."
      >
        <Skeleton data={plugins.data} sample={samplePlugins} label="Loading the plugins">
          {(list) => <PluginList plugins={list} />}
        </Skeleton>
      </Section>
      <Section
        title="Install a plugin"
        description="Installing a plugin of the same name replaces it. What it provides is usable at once."
      >
        <InstallForm />
      </Section>
    </div>
  )
}

function PluginList({ plugins }: { plugins: c.Plugin[] }) {
  if (plugins.length === 0) {
    return (
      <EmptyState icon={PuzzleIcon} title="No plugins installed">
        Install one with the form below, such as pm2.
      </EmptyState>
    )
  }

  return (
    <ul className="flex flex-col divide-y">
      {plugins.map((p) => (
        <li key={p.path} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <span className="font-medium">{p.name}</span>
            <span className="truncate font-mono text-xs text-muted-foreground">{p.path}</span>
            <RemovePlugin plugin={p} />
          </div>
          <div className="flex flex-wrap gap-1.5">
            {p.provides.map((s) => (
              <Badge key={s} variant="secondary" className="font-mono">
                {s}
              </Badge>
            ))}
            {p.commands.map((cmd) => (
              <Badge key={cmd} variant="outline" className="font-mono">
                lo {cmd}
              </Badge>
            ))}
          </div>
          {p.usedBy.length > 0 && (
            <p className="text-sm text-muted-foreground">
              Used by <span className="font-medium text-foreground">{p.usedBy.join(", ")}</span>; remove those first to
              remove it.
            </p>
          )}
          {p.problem !== undefined && (
            <p className="flex items-start gap-1.5 text-sm text-amber-600 dark:text-amber-400">
              <TriangleAlertIcon className="mt-0.5 size-4 shrink-0" />
              <span className="break-all">Not used: {p.problem}</span>
            </p>
          )}
        </li>
      ))}
    </ul>
  )
}

/** RemovePlugin is lo plugin rm, after the user confirms it; a plugin something uses cannot be removed. */
function RemovePlugin({ plugin }: { plugin: c.Plugin }) {
  const remove = useRemovePlugin()
  const inUse = plugin.usedBy.length > 0

  return (
    <Confirm
      trigger={
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={inUse ? `${plugin.name} is in use` : `Remove ${plugin.name}`}
          title={inUse ? `In use by ${plugin.usedBy.join(", ")}` : undefined}
          disabled={inUse}
          className="ml-auto self-center"
        >
          <Trash2Icon className="text-red-600" />
        </Button>
      }
      title={`Remove ${plugin.name}?`}
      description={`It deletes ${plugin.path}; what it provides (${plugin.provides.join(", ") || "nothing"}) is no longer available, until it is installed again.`}
      action="Remove"
      run={async () => {
        const p = await remove.mutateAsync(plugin.name)

        return `${p.name} removed`
      }}
    />
  )
}

const schema = z.object({
  source: z.string().trim().min(1, "A plugin's name, a URL or a file"),
  sha256: z
    .string()
    .trim()
    .regex(/^([0-9a-f]{64})?$/iu, "A sha256 is 64 hex digits"),
})

type Form = z.infer<typeof schema>

function InstallForm() {
  const install = useInstallPlugin()
  const form = useForm<Form>({ resolver: zodResolver(schema), defaultValues: { source: "", sha256: "" } })

  return (
    <form
      onSubmit={(e) => {
        void form.handleSubmit(({ source, sha256 }) => {
          install.mutate(
            { source, sha256: sha256 || undefined },
            toasts(
              (p) => `${p.name} installed`,
              () => {
                form.reset()
              }
            )
          )
        })(e)
      }}
    >
      <FieldGroup>
        <TextField
          control={form.control}
          name="source"
          id="plugin-source"
          label="Plugin"
          placeholder="pm2"
          autoComplete="off"
          description="A name installs the official plugin from the release of this localspace, checked against its checksums. A URL or a file path installs that binary."
        />
        <TextField
          control={form.control}
          name="sha256"
          id="plugin-sha256"
          label="SHA-256 (optional)"
          className="font-mono"
          autoComplete="off"
          description="For a URL or a file: the binary must match it."
        />
        <div className="flex justify-end">
          <Button type="submit" disabled={install.isPending}>
            <BusyIcon busy={install.isPending} data-icon="inline-start" />
            Install
          </Button>
        </div>
      </FieldGroup>
    </form>
  )
}
