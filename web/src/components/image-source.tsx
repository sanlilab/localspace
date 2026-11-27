import { FrameworkLogo } from "@/components/framework-logo"

/** splitImage parts an image reference into its name and tag: chrislusf/seaweedfs:4.55 → chrislusf/seaweedfs, 4.55. */
function splitImage(image: string) {
  const at = image.lastIndexOf(":")

  return at > image.lastIndexOf("/")
    ? { name: image.slice(0, at), tag: image.slice(at + 1) }
    : { name: image, tag: "latest" }
}

/**
 * ImageSource is where an image service comes from, shown where a built service shows its repository and ref: the
 * Docker whale, the image's name and its tag.
 */
export function ImageSource({ image, inline = false }: { image: string; inline?: boolean }) {
  const { name, tag } = splitImage(image)

  if (inline) {
    return (
      <span className="flex items-center gap-2 text-sm">
        <FrameworkLogo framework="docker" className="size-5" />
        <span className="font-medium">{name}</span>
        <span className="-ml-2 text-muted-foreground">:{tag}</span>
      </span>
    )
  }

  return (
    <div className="flex items-center gap-2" title={image}>
      <FrameworkLogo framework="docker" />
      <div className="min-w-0">
        <div className="max-w-40 truncate text-sm">{name}</div>
        <div className="max-w-40 truncate text-xs text-muted-foreground">{tag}</div>
      </div>
    </div>
  )
}
