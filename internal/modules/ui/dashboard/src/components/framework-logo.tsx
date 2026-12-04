import { BoxIcon, CloudIcon, HardDriveIcon, TerminalIcon } from "lucide-react"
import type { ComponentProps } from "react"
import {
  siAstro,
  siBun,
  siDeno,
  siDjango,
  siDocker,
  siExpress,
  siFastapi,
  siFastify,
  siFlask,
  siGo,
  siLaravel,
  siMongodb,
  siNestjs,
  siNextdotjs,
  siNodedotjs,
  siNuxt,
  siOpenjdk,
  siPhp,
  siPostgresql,
  siPython,
  siRedis,
  siRuby,
  siRubyonrails,
  siRust,
  siStrapi,
  siSvelte,
  siVite,
  siGithub,
  siGitlab,
  siBitbucket,
  type SimpleIcon,
} from "simple-icons"

import { signalDot, type Signal } from "@/components/tone-tag"
import { cn } from "cn"

/** Logos by what discovery reports (internal/core/discover) and by resource kind; bundled, so they work offline. */
const icons: Record<string, { icon: SimpleIcon; label: string }> = {
  nestjs: { icon: siNestjs, label: "NestJS" },
  nextjs: { icon: siNextdotjs, label: "Next.js" },
  nuxt: { icon: siNuxt, label: "Nuxt" },
  strapi: { icon: siStrapi, label: "Strapi" },
  sveltekit: { icon: siSvelte, label: "SvelteKit" },
  astro: { icon: siAstro, label: "Astro" },
  vite: { icon: siVite, label: "Vite" },
  express: { icon: siExpress, label: "Express" },
  fastify: { icon: siFastify, label: "Fastify" },
  node: { icon: siNodedotjs, label: "Node.js" },
  go: { icon: siGo, label: "Go" },
  fastapi: { icon: siFastapi, label: "FastAPI" },
  django: { icon: siDjango, label: "Django" },
  flask: { icon: siFlask, label: "Flask" },
  python: { icon: siPython, label: "Python" },
  rails: { icon: siRubyonrails, label: "Rails" },
  ruby: { icon: siRuby, label: "Ruby" },
  java: { icon: siOpenjdk, label: "Java" },
  rust: { icon: siRust, label: "Rust" },
  laravel: { icon: siLaravel, label: "Laravel" },
  php: { icon: siPhp, label: "PHP" },
  deno: { icon: siDeno, label: "Deno" },
  bun: { icon: siBun, label: "Bun" },
  postgres: { icon: siPostgresql, label: "PostgreSQL" },
  redis: { icon: siRedis, label: "Redis" },
  mongo: { icon: siMongodb, label: "MongoDB" },
  docker: { icon: siDocker, label: "Docker" },
  github: { icon: siGithub, label: "GitHub" },
  gitlab: { icon: siGitlab, label: "GitLab" },
  bitbucket: { icon: siBitbucket, label: "Bitbucket" },
}

/** remoteLogo is the framework that draws a unit which runs elsewhere: a cloud, whatever the unit would be here. */
export const remoteLogo = "remote"

/** Logos whose brand color is black would vanish on a dark background; they take the text color. */
const dark = new Set(["000000", "0A0A0A", "092E20", "181717"])

/** frameworkLabel names what a service is built with, or how it runs when discovery recognized nothing. */
export function frameworkLabel(framework: string | undefined, run?: string) {
  const inner = innerOf(framework)

  if (run === "container") {
    return inner ? `${icons[inner].label} in Docker` : "Docker"
  }

  if (framework && framework in icons) {
    return icons[framework].label
  }
  if (framework === "volume") {
    return "Volume"
  }
  if (framework === remoteLogo) {
    return "Remote"
  }

  return run === "process" ? "Process" : "Container"
}

/** innerOf is the framework a service is built with, when discovery named one beyond Docker itself. */
function innerOf(framework: string | undefined) {
  return framework && framework !== "docker" && framework in icons ? framework : undefined
}

/**
 * ServiceLogo draws how a service runs: a container is the Docker whale with what runs inside as a badge at its top
 * right, like an online dot; a process is its framework's logo.
 */
export function ServiceLogo({ framework, run, className }: LogoProps) {
  if (run !== "container") {
    return <FrameworkLogo framework={framework} run={run} className={className} />
  }

  const inner = innerOf(framework)

  return (
    <span className="relative inline-flex shrink-0">
      <FrameworkLogo framework="docker" className={className} />
      {inner && (
        <span className="absolute -top-1.5 -right-1.5 grid size-3.5 place-items-center rounded-full bg-background shadow-xs ring-1 ring-border">
          <FrameworkLogo framework={inner} className="size-2.5" />
        </span>
      )}
    </span>
  )
}

/** statusSignals are the statuses a unit's dot marks with a color; the dot of any other is gray. */
const statusSignals: Partial<Record<string, Signal>> = {
  running: "ok",
  ready: "ok",
  starting: "amber",
  failed: "bad",
  exited: "bad",
  reachable: "ok",
  unreachable: "bad",
}

/** statusSignal is the signal a unit's status shows with, or undefined for a status that has no color. */
export function statusSignal(status: string | undefined) {
  return statusSignals[status ?? ""]
}

/** StatusDot is the dot that marks a unit's status on the corner of what it belongs to. */
export function StatusDot({ status, className }: { status: string; className?: string }) {
  const signal = statusSignal(status)

  return (
    <span
      className={cn(
        "absolute size-2 rounded-full ring-2 ring-card",
        signal === undefined ? "bg-zinc-400" : signalDot[signal],
        className
      )}
    >
      {/* The dot's color is not the only cue: screen readers hear the status after the logo's name. */}
      <span className="sr-only">{status}</span>
    </span>
  )
}

/**
 * UnitAvatar is a service's or resource's logo in a fixed square, so a row of them lines up like profile pictures
 * side by side whatever each logo's shape; with a status, a dot sits on the square's corner.
 */
export function UnitAvatar({
  framework,
  run,
  status,
  className,
  ...props
}: LogoProps & { status?: string } & Omit<ComponentProps<"span">, "className">) {
  return (
    <span className={cn("relative inline-grid size-7 shrink-0 place-items-center", className)} {...props}>
      <ServiceLogo framework={framework} run={run} />
      {status !== undefined && <StatusDot status={status} className="right-0 bottom-0" />}
    </span>
  )
}

interface LogoProps {
  /** framework is a discovered framework or a resource kind. */
  framework: string | undefined
  run?: string
  className?: string
}

/** FrameworkLogo draws a service's framework, or a generic container, process or volume icon. */
export function FrameworkLogo({ framework, run, className }: LogoProps) {
  const known = framework ? icons[framework] : undefined
  const size = cn("size-5 shrink-0", className)

  if (known === undefined) {
    const Fallback =
      framework === remoteLogo
        ? CloudIcon
        : framework === "volume"
          ? HardDriveIcon
          : run === "process"
            ? TerminalIcon
            : BoxIcon

    return <Fallback className={cn(size, "text-muted-foreground")} aria-label={frameworkLabel(framework, run)} />
  }

  return (
    <svg
      viewBox="0 0 24 24"
      role="img"
      aria-label={known.label}
      className={size}
      fill={dark.has(known.icon.hex) ? "currentColor" : `#${known.icon.hex}`}
    >
      <title>{known.label}</title>
      <path d={known.icon.path} />
    </svg>
  )
}
