import { ExternalLinkIcon, FolderGitIcon } from "lucide-react"

import type * as c from "@/types/api"
import { FrameworkLogo } from "@/components/framework-logo"
import { Button } from "@/components/ui/button"
import { RepoAvatar } from "@/components/repo-avatar"
import { stopRowClick } from "@/utils/rows"

/** host names where a repository is hosted: the code host's owner/name, another host's name, or this machine. */
function host(remote: c.Remote | undefined) {
  if (remote?.provider && remote.owner) {
    return `${remote.owner}/${remote.name}`
  }

  return remote?.url ? new URL(remote.url).host : "on this machine"
}

/** Code hosts by provider: their name and where a commit's page is under a repository's. */
const hosts: Partial<Record<string, { label: string; commit: string }>> = {
  github: { label: "GitHub", commit: "/commit/" },
  gitlab: { label: "GitLab", commit: "/-/commit/" },
  bitbucket: { label: "Bitbucket", commit: "/commits/" },
}

/** commitURL is a commit's page on the repository's code host; undefined when origin is not one localspace knows. */
export function commitURL(remote: c.Remote | undefined, sha: string) {
  const at = remote?.provider ? hosts[remote.provider] : undefined

  return at && remote?.url ? `${remote.url}${at.commit}${sha}` : undefined
}

/** RemoteLink is a button to the repository's page on its host, with the host's logo; nothing for a local repository. */
export function RemoteLink({ remote }: { remote: c.Remote | undefined }) {
  if (!remote?.url) {
    return null
  }

  const label = remote.provider ? (hosts[remote.provider]?.label ?? remote.provider) : new URL(remote.url).host

  return (
    <Button variant="outline" size="sm" asChild>
      <a href={remote.url} target="_blank" rel="noreferrer">
        {remote.provider ? (
          <FrameworkLogo framework={remote.provider} className="size-4" />
        ) : (
          <ExternalLinkIcon data-icon="inline-start" />
        )}
        Open on {label}
      </a>
    </Button>
  )
}

/** RemoteHost is where a repository is hosted: the code host's logo (a folder for this machine) and its place there. */
export function RemoteHost({ remote, className }: { remote: c.Remote | undefined; className?: string }) {
  return (
    <span className={className ?? "flex items-center gap-1 text-xs text-muted-foreground"}>
      {remote?.provider ? (
        <FrameworkLogo framework={remote.provider} className="size-3" />
      ) : (
        <FolderGitIcon className="size-3 shrink-0" />
      )}
      <span className="truncate">{host(remote)}</span>
    </span>
  )
}

/**
 * RepoSource is where a built service's code comes from: the repository's avatar and name over where it is hosted,
 * linking to its page on that host when origin points to one.
 */
export function RepoSource({ repo, remote }: { repo: string; remote?: c.Remote }) {
  const body = (
    <>
      <RepoAvatar remote={remote} name={repo} />
      <div className="min-w-0">
        <div className="max-w-48 truncate text-sm group-hover:underline">{repo}</div>
        <RemoteHost remote={remote} className="flex max-w-48 items-center gap-1 text-xs text-muted-foreground" />
      </div>
    </>
  )

  if (!remote?.url) {
    return <div className="flex items-center gap-2">{body}</div>
  }

  return (
    <a
      href={remote.url}
      target="_blank"
      rel="noreferrer"
      title={`Open ${host(remote)}`}
      className="group flex w-fit items-center gap-2"
      // The link opens the host's page, not the row it sits in.
      onClick={stopRowClick}
    >
      {body}
    </a>
  )
}
