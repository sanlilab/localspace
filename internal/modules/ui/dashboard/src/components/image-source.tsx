import type { MouseEvent } from "react"

import { FrameworkLogo } from "@/components/framework-logo"

/** splitImage parts an image reference into its name and tag: chrislusf/seaweedfs:4.55 → chrislusf/seaweedfs, 4.55. */
function splitImage(image: string) {
  const at = image.lastIndexOf(":")

  return at > image.lastIndexOf("/")
    ? { name: image.slice(0, at), tag: image.slice(at + 1) }
    : { name: image, tag: "latest" }
}

const stop = (e: MouseEvent) => {
  e.stopPropagation()
}

/**
 * registry is where an image's page is and what to call it: Docker Hub for a name without a registry host (official
 * images under _/), else the registry's own page for the name, as ghcr.io serves one.
 */
function registry(name: string) {
  const first = name.split("/")[0]
  if (name.includes("/") && (first.includes(".") || first.includes(":") || first === "localhost")) {
    return { url: `https://${name}`, label: first }
  }

  return {
    url: `https://hub.docker.com/${name.includes("/") ? "r" : "_"}/${name}`,
    label: "Docker Hub",
  }
}

/**
 * ImageSource is where an image service comes from, shown where a built service shows its repository: the Docker
 * whale, the image's name, and its tag and registry, linking to the image's page there.
 */
export function ImageSource({ image, inline = false }: { image: string; inline?: boolean }) {
  const { name, tag } = splitImage(image)
  const at = registry(name)

  if (inline) {
    return (
      <a
        href={at.url}
        target="_blank"
        rel="noreferrer"
        title={`Open ${image} on ${at.label}`}
        className="flex items-center gap-2 text-sm"
        onClick={stop}
      >
        <FrameworkLogo framework="docker" className="size-5" />
        <span className="font-medium hover:underline">{name}</span>
        <span className="-ml-2 text-muted-foreground">:{tag}</span>
        <span className="text-muted-foreground">· {at.label}</span>
      </a>
    )
  }

  return (
    <a
      href={at.url}
      target="_blank"
      rel="noreferrer"
      title={`Open ${image} on ${at.label}`}
      className="group flex w-fit items-center gap-2"
      // The link opens the registry's page, not the row it sits in.
      onClick={stop}
    >
      <FrameworkLogo framework="docker" className="size-6" />
      <div className="min-w-0">
        <div className="max-w-48 truncate text-sm group-hover:underline">{name}</div>
        <div className="max-w-48 truncate text-xs text-muted-foreground">
          {tag} · {at.label}
        </div>
      </div>
    </a>
  )
}
