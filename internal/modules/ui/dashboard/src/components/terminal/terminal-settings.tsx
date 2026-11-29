import { MaximizeIcon, MinimizeIcon, MinusIcon, PlusIcon, Settings2Icon } from "lucide-react"

import { Segmented } from "@/components/segmented"
import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Switch } from "@/components/ui/switch"
import {
  maxFont,
  minFont,
  updateTerminalSettings,
  useTerminalSettings,
  type TerminalSettings,
} from "@/stores/terminal-settings"

const themes: { value: TerminalSettings["theme"]; label: string }[] = [
  { value: "dark", label: "Dark" },
  { value: "light", label: "Light" },
  { value: "app", label: "Like the app" },
]

const cursors: { value: TerminalSettings["cursor"]; label: string }[] = [
  { value: "block", label: "Block" },
  { value: "bar", label: "Bar" },
  { value: "underline", label: "Underline" },
]

/** TerminalSettingsButton opens the settings every terminal shares: theme, font size and cursor. */
export function TerminalSettingsButton() {
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label="Terminal settings">
          <Settings2Icon />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-72">
        <TerminalFields />
      </PopoverContent>
    </Popover>
  )
}

/** FullscreenButton puts a terminal on full screen, or takes it back when it is. */
export function FullscreenButton({ full, onClick }: { full: boolean; onClick: () => void }) {
  return (
    <Button variant="ghost" size="icon-sm" aria-label={full ? "Exit full screen" : "Full screen"} onClick={onClick}>
      {full ? <MinimizeIcon /> : <MaximizeIcon />}
    </Button>
  )
}

/** TerminalFields are the terminal settings, in a terminal's popover and on the settings page alike. */
export function TerminalFields() {
  const settings = useTerminalSettings()

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <Label>Theme</Label>
        <Segmented
          size="sm"
          value={settings.theme}
          options={themes}
          onValueChange={(theme) => {
            updateTerminalSettings({ theme })
          }}
        />
      </div>
      <div className="flex items-center justify-between">
        <Label>Font size</Label>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="icon-xs"
            aria-label="Smaller"
            disabled={settings.fontSize <= minFont}
            onClick={() => {
              updateTerminalSettings({ fontSize: settings.fontSize - 1 })
            }}
          >
            <MinusIcon />
          </Button>
          <span className="w-6 text-center text-sm tabular-nums">{settings.fontSize}</span>
          <Button
            variant="outline"
            size="icon-xs"
            aria-label="Larger"
            disabled={settings.fontSize >= maxFont}
            onClick={() => {
              updateTerminalSettings({ fontSize: settings.fontSize + 1 })
            }}
          >
            <PlusIcon />
          </Button>
        </div>
      </div>
      <div className="flex flex-col gap-2">
        <Label>Cursor</Label>
        <Segmented
          size="sm"
          value={settings.cursor}
          options={cursors}
          onValueChange={(cursor) => {
            updateTerminalSettings({ cursor })
          }}
        />
      </div>
      <div className="flex items-center justify-between">
        <Label htmlFor="cursor-blink">Blinking cursor</Label>
        <Switch
          id="cursor-blink"
          checked={settings.cursorBlink}
          onCheckedChange={(v) => {
            updateTerminalSettings({ cursorBlink: v })
          }}
        />
      </div>
    </div>
  )
}
