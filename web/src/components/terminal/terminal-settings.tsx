import { MaximizeIcon, MinimizeIcon, MinusIcon, PlusIcon, Settings2Icon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Switch } from "@/components/ui/switch"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { maxFont, minFont, updateTerminalSettings, useTerminalSettings } from "@/stores/terminal-settings"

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
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={settings.theme}
          onValueChange={(v) => {
            if (v === "app" || v === "dark" || v === "light") {
              updateTerminalSettings({ theme: v })
            }
          }}
        >
          <ToggleGroupItem value="dark">Dark</ToggleGroupItem>
          <ToggleGroupItem value="light">Light</ToggleGroupItem>
          <ToggleGroupItem value="app">Like the app</ToggleGroupItem>
        </ToggleGroup>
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
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={settings.cursor}
          onValueChange={(v) => {
            if (v === "block" || v === "bar" || v === "underline") {
              updateTerminalSettings({ cursor: v })
            }
          }}
        >
          <ToggleGroupItem value="block">Block</ToggleGroupItem>
          <ToggleGroupItem value="bar">Bar</ToggleGroupItem>
          <ToggleGroupItem value="underline">Underline</ToggleGroupItem>
        </ToggleGroup>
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
