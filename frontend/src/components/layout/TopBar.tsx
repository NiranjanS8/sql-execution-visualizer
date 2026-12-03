import { useEffect, useState } from "react";
import { Settings as SettingsIcon } from "lucide-react";

import { SettingsDialog } from "../../features/settings/SettingsDialog";
import { ConnectionStatus } from "../feedback/ConnectionStatus";
import { Button } from "../ui/Button";
import { ThemeToggle } from "../ui/ThemeToggle";

function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  return (
    target.isContentEditable ||
    target.tagName === "INPUT" ||
    target.tagName === "TEXTAREA" ||
    target.tagName === "SELECT"
  );
}

export function TopBar() {
  const [settingsOpen, setSettingsOpen] = useState(false);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "?" || event.metaKey || event.ctrlKey || event.altKey) {
        return;
      }
      if (isTypingTarget(event.target) || document.querySelector('[role="dialog"]')) {
        return;
      }
      event.preventDefault();
      setSettingsOpen(true);
    };

    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, []);

  return (
    <header className="flex h-12 shrink-0 items-center gap-3 border-b border-line bg-panel px-4">
      <div className="flex items-center gap-2.5">
        <span className="grid size-6 place-items-center rounded-md border border-line bg-elevated">
          <svg viewBox="0 0 16 16" className="size-3.5 text-accent" aria-hidden="true" fill="none">
            <path
              d="M3.5 3.5v9M3.5 8h5M8.5 4.5v7"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
            />
          </svg>
        </span>
        <span className="text-[13px] font-semibold tracking-tight">QueryLens</span>
        <span className="hidden text-[11px] text-ink-faint md:inline">visual SQL execution</span>
      </div>

      <div className="ml-auto flex items-center gap-2">
        <ConnectionStatus />
        <ThemeToggle />
        <Button onClick={() => setSettingsOpen(true)} aria-label="Settings" title="Settings">
          <SettingsIcon className="size-3.5" aria-hidden="true" />
          <span className="hidden sm:inline">Settings</span>
        </Button>
      </div>

      <SettingsDialog open={settingsOpen} onClose={() => setSettingsOpen(false)} />
    </header>
  );
}
