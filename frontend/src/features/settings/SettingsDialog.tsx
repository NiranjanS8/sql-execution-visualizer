import { useRef, type KeyboardEvent, type ReactNode } from "react";
import { Info, Keyboard, Monitor, Moon, SlidersHorizontal, Sun } from "lucide-react";

import {
  EDITOR_FONT_SIZES,
  useEditorPreferences,
} from "../../app/providers/editorPreferencesContext";
import { useTheme, type ThemePreference } from "../../app/providers/themeContext";
import { Button } from "../../components/ui/Button";
import { Dialog } from "../../components/ui/Dialog";
import { cn } from "../../lib/cn";
import { useHealth } from "../health/useHealth";

type SettingsDialogProps = {
  open: boolean;
  onClose: () => void;
};

const themes: { value: ThemePreference; label: string; icon: typeof Moon }[] = [
  { value: "dark", label: "Dark", icon: Moon },
  { value: "light", label: "Light", icon: Sun },
  { value: "system", label: "System", icon: Monitor },
];

const shortcuts = [
  { keys: "Ctrl/Cmd + Enter", action: "Run the current query" },
  { keys: "Esc", action: "Cancel a running query or close a dialog" },
  { keys: "Ctrl/Cmd + Space", action: "Open SQL suggestions" },
  { keys: "?", action: "Open settings (outside the editor)" },
];

const serverLimits = [
  { label: "Result rows", value: "1,000" },
  { label: "Sample rows per operator", value: "5" },
  { label: "SQL length", value: "10,000 characters" },
  { label: "Query timeout", value: "5 seconds" },
];

function Section({
  title,
  description,
  icon: Icon,
  children,
}: {
  title: string;
  description: string;
  icon: typeof Info;
  children: ReactNode;
}) {
  return (
    <section className="border-b border-line pb-5 last:border-0 last:pb-0">
      <div className="flex items-start gap-2.5">
        <Icon className="mt-0.5 size-4 shrink-0 text-ink-faint" aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <h3 className="text-xs font-semibold">{title}</h3>
          <p className="mt-0.5 text-[11px] leading-relaxed text-ink-faint">{description}</p>
          <div className="mt-3">{children}</div>
        </div>
      </div>
    </section>
  );
}

export function SettingsDialog({ open, onClose }: SettingsDialogProps) {
  const { preference, setPreference } = useTheme();
  const { fontSize, wrap, setFontSize, setWrap, reset } = useEditorPreferences();
  const health = useHealth();
  const themeGroup = useRef<HTMLDivElement>(null);

  const handleReset = () => {
    setPreference("system");
    reset();
  };

  const handleThemeKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) {
      return;
    }
    event.preventDefault();

    const radios = Array.from(
      themeGroup.current?.querySelectorAll<HTMLButtonElement>('[role="radio"]') ?? [],
    );
    if (radios.length === 0) {
      return;
    }

    const currentIndex = radios.findIndex((radio) => radio.getAttribute("aria-checked") === "true");
    const isPrevious = event.key === "ArrowLeft" || event.key === "ArrowUp";
    const nextIndex =
      event.key === "Home"
        ? 0
        : event.key === "End"
          ? radios.length - 1
          : (currentIndex + (isPrevious ? -1 : 1) + radios.length) % radios.length;

    const nextTheme = themes[nextIndex];
    if (nextTheme) {
      setPreference(nextTheme.value);
    }
    radios[nextIndex]?.focus();
  };

  return (
    <Dialog
      open={open}
      title="Settings"
      description="Appearance, editor behaviour, limits, and shortcuts."
      onClose={onClose}
      size="lg"
      footer={<Button onClick={onClose}>Close</Button>}
    >
      <div className="space-y-5">
        <Section
          title="Appearance"
          description="The theme is stored in this browser and follows the system setting when chosen."
          icon={SlidersHorizontal}
        >
          <div
            ref={themeGroup}
            role="radiogroup"
            aria-label="Theme"
            onKeyDown={handleThemeKeyDown}
            className="flex flex-wrap gap-2"
          >
            {themes.map(({ value, label, icon: Icon }) => (
              <button
                key={value}
                type="button"
                role="radio"
                aria-checked={preference === value}
                tabIndex={preference === value ? 0 : -1}
                onClick={() => setPreference(value)}
                className={cn(
                  "inline-flex h-8 items-center gap-1.5 rounded-sm border px-3 text-xs font-medium transition-colors",
                  preference === value
                    ? "border-accent bg-accent/10 text-ink"
                    : "border-line text-ink-muted hover:bg-hover hover:text-ink",
                )}
              >
                <Icon className="size-3.5" aria-hidden="true" />
                {label}
              </button>
            ))}
          </div>
        </Section>

        <Section
          title="Editor"
          description="Preferences apply to the SQL editor immediately and are kept for this browser."
          icon={SlidersHorizontal}
        >
          <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
            <label className="flex items-center gap-2 text-xs text-ink-muted">
              Font size
              <select
                value={fontSize}
                onChange={(event) =>
                  setFontSize(Number(event.target.value) as (typeof EDITOR_FONT_SIZES)[number])
                }
                className="h-7 rounded-sm border border-line bg-panel px-2 text-xs text-ink"
              >
                {EDITOR_FONT_SIZES.map((size) => (
                  <option key={size} value={size}>
                    {size}px
                  </option>
                ))}
              </select>
            </label>

            <label className="flex items-center gap-2 text-xs text-ink-muted">
              <input
                type="checkbox"
                checked={wrap}
                onChange={(event) => setWrap(event.target.checked)}
                className="size-3.5 accent-accent"
              />
              Wrap long lines
            </label>
          </div>
        </Section>

        <Section
          title="Server limits"
          description="Default limits enforced by the backend. Environment variables can override them; the UI does not change server behaviour."
          icon={Info}
        >
          <dl className="grid gap-x-6 gap-y-2 sm:grid-cols-2">
            {serverLimits.map((limit) => (
              <div key={limit.label} className="flex items-baseline justify-between gap-3">
                <dt className="text-[11px] text-ink-muted">{limit.label}</dt>
                <dd className="font-mono text-[11px] text-ink">{limit.value}</dd>
              </div>
            ))}
          </dl>
          <p className="mt-2 text-[10px] leading-relaxed text-ink-faint">
            See docs/api.md for the full contract and environment variable names.
          </p>
        </Section>

        <Section
          title="Keyboard shortcuts"
          description="Most shortcuts work from the workbench; settings can be opened from anywhere outside a text field."
          icon={Keyboard}
        >
          <dl className="space-y-1.5">
            {shortcuts.map((shortcut) => (
              <div key={shortcut.keys} className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <dt className="min-w-36 font-mono text-[11px] text-ink">{shortcut.keys}</dt>
                <dd className="text-[11px] text-ink-muted">{shortcut.action}</dd>
              </div>
            ))}
          </dl>
        </Section>

        <Section
          title="About"
          description="A local-first workbench for understanding how SQL executes."
          icon={Info}
        >
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-[11px] text-ink-muted">
            <span>
              API{" "}
              <span className="font-mono text-ink">
                {health.data ? `v${health.data.version}` : "—"}
              </span>
            </span>
            <Button onClick={handleReset}>Reset preferences</Button>
          </div>
        </Section>
      </div>
    </Dialog>
  );
}
