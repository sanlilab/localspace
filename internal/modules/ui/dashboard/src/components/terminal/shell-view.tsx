import { RotateCwIcon } from "lucide-react"
import { useEffect, useEffectEvent, useRef, useState } from "react"

import { openTerminal, useAppearance, type OpenTerminal } from "@/components/terminal/log-terminal"
import { FullscreenButton, TerminalSettingsButton } from "@/components/terminal/terminal-settings"
import { useFullscreen } from "@/hooks/use-fullscreen"
import { PortalContainer } from "@/lib/portal-container"
import { sessionProtocol, sessionSecret } from "@/lib/session.store"
import { useTerminalAppearance } from "@/stores/terminal-settings"
import { Button } from "@/components/ui/button"
import { cn } from "cn"

/** socketURL is a WebSocket on the server the page came from. */
function socketURL(path: string) {
  const scheme = location.protocol === "https:" ? "wss:" : "ws:"

  return `${scheme}//${location.host}${path}`
}

/** shellProtocol is the subprotocol of a terminal (internal/modules/ui/shell.go). */
const shellProtocol = "lo.shell"

/** socketProtocols are the terminal's subprotocol and the one that carries the session. */
function socketProtocols(): string[] {
  const secret = sessionSecret()

  return secret === null ? [shellProtocol] : [shellProtocol, sessionProtocol + secret]
}

interface ShellViewProps {
  workspace: string
  service: string
  /** container is a service that runs in a container, whose shell runs inside it. */
  container: boolean
}

/**
 * ShellView is a terminal attached to a shell in a service: inside its container, or in its directory with its env
 * for a process, as `lo exec <workspace> <service> -- sh` gives. The shell lives while the view is open; the view goes
 * on full screen.
 */
export function ShellView({ workspace, service, container }: ShellViewProps) {
  const [session, setSession] = useState(0)
  const [ended, setEnded] = useState(false)
  const screen = useFullscreen<HTMLDivElement>()

  return (
    <div ref={screen.ref} className={cn("flex flex-col gap-3", screen.full && "bg-background p-4")}>
      <div className="flex items-center gap-3">
        <p className="text-sm text-muted-foreground">
          {container
            ? `A shell inside ${service}'s container`
            : `A shell on this machine in ${service}'s directory, with its env`}
          ; closing the tab ends it. From a terminal:{" "}
          <code>
            lo exec {workspace} {service} -- sh
          </code>
        </p>
        {ended && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              setEnded(false)
              setSession((s) => s + 1)
            }}
          >
            <RotateCwIcon data-icon="inline-start" />
            New shell
          </Button>
        )}
        <div className="ml-auto flex items-center gap-3">
          <PortalContainer value={screen.container}>
            <TerminalSettingsButton />
          </PortalContainer>
          <FullscreenButton full={screen.full} onClick={screen.toggle} />
        </div>
      </div>
      {/* A new key opens a new terminal and a new shell. */}
      <TerminalSession
        key={session}
        path={`/api/workspaces/${encodeURIComponent(workspace)}/services/${encodeURIComponent(service)}/shell`}
        onEnd={() => {
          setEnded(true)
        }}
        className={screen.full ? "min-h-0 flex-1" : undefined}
      />
    </div>
  )
}

interface TerminalSessionProps {
  /** path is the WebSocket that runs the command on a pseudo-terminal, such as a service's shell. */
  path: string
  onEnd: () => void
  /** command is the command line the socket runs, shown at a prompt first as if typed into a terminal. */
  command?: string
  className?: string
}

/** TerminalSession is a terminal attached to a command the server runs on a pseudo-terminal, while it is open. */
export function TerminalSession({ path, onEnd, command, className = "h-[32rem]" }: TerminalSessionProps) {
  const box = useRef<HTMLDivElement>(null)
  const term = useRef<OpenTerminal | null>(null)
  const ended = useEffectEvent(onEnd)
  const appearance = useTerminalAppearance()

  useEffect(() => {
    const t = box.current === null ? null : openTerminal(box.current, {})
    term.current = t
    if (command !== undefined) {
      t?.terminal.write(`\u001B[32m$\u001B[0m ${command}\r\n`)
    }
    const socket = new WebSocket(socketURL(path), socketProtocols())
    socket.binaryType = "arraybuffer"
    const encoder = new TextEncoder()

    const sendSize = () => {
      if (t && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ cols: t.terminal.cols, rows: t.terminal.rows }))
      }
    }

    socket.addEventListener("open", () => {
      sendSize()
      t?.terminal.focus()
    })
    socket.addEventListener("message", (e: MessageEvent<ArrayBuffer>) => {
      t?.terminal.write(new Uint8Array(e.data))
    })
    socket.addEventListener("close", (e) => {
      t?.terminal.write(`\r\n\u001B[2m[${e.reason || "disconnected"}]\u001B[0m\r\n`)
      ended()
    })
    const typed = t?.terminal.onData((data) => {
      if (socket.readyState === WebSocket.OPEN) {
        socket.send(encoder.encode(data))
      }
    })
    const resized = t?.terminal.onResize(sendSize)

    return () => {
      typed?.dispose()
      resized?.dispose()
      socket.close()
      t?.dispose()
      term.current = null
    }
  }, [path, command])
  useAppearance(term, appearance.options)

  return (
    <div
      className={cn("overflow-hidden rounded-lg border p-2", className)}
      style={{ background: appearance.background }}
    >
      <div ref={box} className="size-full" />
    </div>
  )
}
