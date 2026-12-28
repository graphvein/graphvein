// The Settings page's Appearance section: this browser's theme, System
// (follows the operating system, live), Light or Dark, and its colour
// preset. Like Storage it is outside graphvein.yaml; both choices are kept
// in this browser (lib/themeChoice.ts) and apply at once.

import { Check } from "lucide-react";
import { useRef } from "react";

import { usePreset, useTheme } from "@/hooks/useTheme";
import { DEFAULT_PRESET, PRESETS, THEME_CHOICES, type AppliedTheme, type PresetId } from "@/lib/themeChoice";
import { cn } from "@/lib/utils";

/** APPEARANCE_ANCHOR is the section's anchor (#/settings?at=appearance). */
export const APPEARANCE_ANCHOR = "settings-appearance";

/** ThemeSetting is the segmented System / Light / Dark control, in the
 * style of the page's Show filter. */
export function ThemeSetting({ labelledBy }: { labelledBy?: string }) {
  const theme = useTheme();
  return (
    <div className="grid gap-1" data-testid="theme-setting">
      <div
        role="radiogroup"
        aria-labelledby={labelledBy}
        aria-label={labelledBy === undefined ? "Appearance in this browser" : undefined}
        className="inline-grid w-fit grid-cols-3 gap-0.5 rounded-md border border-input bg-background p-0.5"
      >
        {THEME_CHOICES.map((c) => (
          <button
            key={c.id}
            type="button"
            role="radio"
            aria-checked={theme.choice === c.id}
            data-testid={`theme-${c.id}`}
            onClick={() => {
              theme.choose(c.id);
            }}
            className={cn("h-7 rounded-[5px] px-3 text-[12.5px] whitespace-nowrap", theme.choice === c.id ? "bg-brand-soft font-semibold text-brand-text" : "hover:bg-accent hover:text-foreground")}
          >
            {c.label}
          </button>
        ))}
      </div>
      {!theme.saved && theme.choice !== "system" && <div className="text-[11px] text-stale-text">Not saved: lasts until the page reloads</div>}
    </div>
  );
}

/** PresetPreview is a small page in a preset's own colours: the preset's
 * token rules match this element, so no value is written twice. */
function PresetPreview({ preset, theme }: { preset: PresetId; theme: AppliedTheme }) {
  const bar = "block h-1 rounded-[2px]";
  return (
    <span aria-hidden="true" data-preset={preset} data-theme={theme} className="grid h-[50px] grid-cols-[24px_minmax(0,1fr)] overflow-hidden rounded-[5px] border border-border bg-background">
      <span className="grid content-start gap-1 border-r border-border bg-sidebar px-1 py-1.5">
        <span className={cn(bar, "bg-brand")} />
        <span className={cn(bar, "bg-muted-foreground")} />
        <span className={cn(bar, "w-[70%] bg-muted-foreground")} />
      </span>
      <span className="m-1.5 grid content-start gap-[5px] rounded-[3px] border border-border bg-card p-[5px]">
        <span className={cn(bar, "w-3/5 bg-muted-foreground")} />
        <span className="block h-2 rounded-[2px] border-l-2 border-brand bg-brand-soft" />
        <span className={cn(bar, "w-2/5 bg-brand-text")} />
      </span>
    </span>
  );
}

/** PresetSetting is the row of colour presets. The arrow keys move the
 * choice, as in every radio group. */
export function PresetSetting({ labelledBy }: { labelledBy: string }) {
  const { applied } = useTheme();
  const { preset, saved, choose } = usePreset();
  const box = useRef<HTMLDivElement>(null);
  const step = (by: number) => {
    const i = PRESETS.findIndex((p) => p.id === preset);
    const next = PRESETS[(i + by + PRESETS.length) % PRESETS.length];
    if (next === undefined) return;
    choose(next.id);
    box.current?.querySelector<HTMLButtonElement>(`[data-testid="preset-${next.id}"]`)?.focus();
  };
  return (
    <div className="grid gap-1" data-testid="preset-setting">
      <div
        ref={box}
        role="radiogroup"
        aria-labelledby={labelledBy}
        className="grid grid-cols-[repeat(auto-fill,96px)] gap-2"
        onKeyDown={(e) => {
          const by = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
          if (by === 0) return;
          e.preventDefault();
          step(by);
        }}
      >
        {PRESETS.map((p) => {
          const on = preset === p.id;
          return (
            <button
              key={p.id}
              type="button"
              role="radio"
              aria-checked={on}
              tabIndex={on ? 0 : -1}
              data-testid={`preset-${p.id}`}
              onClick={() => {
                choose(p.id);
              }}
              className={cn("grid gap-[5px] rounded-lg p-1 text-left ring-inset", on ? "ring-2 ring-brand" : "ring-1 ring-input hover:bg-accent")}
            >
              <PresetPreview preset={p.id} theme={applied} />
              <span className={cn("flex h-[19px] items-center justify-between px-[3px] text-[12.5px]", on && "font-semibold")}>
                {p.label}
                {on && <Check aria-hidden="true" className="size-3.5 text-brand-text" />}
              </span>
            </button>
          );
        })}
      </div>
      {!saved && preset !== DEFAULT_PRESET && <div className="text-[11px] text-stale-text">Not saved: lasts until the page reloads</div>}
    </div>
  );
}

/** AppearanceSection is the section card. */
export function AppearanceSection() {
  const theme = useTheme();
  const { preset } = usePreset();
  return (
    <section id={APPEARANCE_ANCHOR} tabIndex={-1} aria-labelledby={`${APPEARANCE_ANCHOR}-h`} className="min-w-0 scroll-mt-4 rounded-lg border bg-card outline-none" data-testid={APPEARANCE_ANCHOR}>
      <header className="flex flex-wrap items-baseline gap-x-2.5 border-b px-4 py-2.5">
        <h2 id={`${APPEARANCE_ANCHOR}-h`} className="m-0 text-[15px] font-semibold">
          Appearance
        </h2>
        <span className="text-[12.5px] text-muted-foreground">light or dark, and the colours of this page</span>
        <span className="flex-1" />
        <span className="inline-flex h-[22px] flex-none items-center rounded-md border border-transparent bg-muted px-1.5 text-[12px] font-medium whitespace-nowrap text-muted-foreground">this browser</span>
      </header>
      <div className="grid grid-cols-[minmax(0,5fr)_minmax(0,7fr)] gap-x-6 gap-y-2 px-4 py-3.5 max-[1100px]:grid-cols-1">
        <div className="grid content-start gap-0.5">
          <span id="settings-theme-label" className="text-[14px] font-medium">
            Theme
          </span>
          <span className="text-[12.5px] text-muted-foreground">System follows your operating system's light or dark setting, also when it changes. Kept in this browser, not in graphvein.yaml.</span>
          <span className="text-[12px] text-muted-foreground">Applies at once.</span>
        </div>
        <div className="grid content-start gap-1.5 text-[13px]">
          <ThemeSetting labelledBy="settings-theme-label" />
          <span className="text-[12.5px] text-muted-foreground" data-testid="theme-in-use">
            In use: <b className="font-semibold text-foreground">{theme.applied === "dark" ? "Dark" : "Light"}</b>
            {theme.choice === "system" && " (from the operating system)"}
          </span>
        </div>
      </div>
      <div className="grid grid-cols-[minmax(0,5fr)_minmax(0,7fr)] gap-x-6 gap-y-2 border-t px-4 py-3.5 max-[1100px]:grid-cols-1">
        <div className="grid content-start gap-0.5">
          <span id="settings-preset-label" className="text-[14px] font-medium">
            Colours
          </span>
          <span className="text-[12.5px] text-muted-foreground">Changes the background, borders and highlights in light and dark. Methods, call statuses and warnings keep their colours.</span>
        </div>
        <div className="grid content-start gap-1.5 text-[13px]">
          <PresetSetting labelledBy="settings-preset-label" />
          <span className="text-[12.5px] text-muted-foreground" data-testid="preset-in-use">
            In use: <b className="font-semibold text-foreground">{PRESETS.find((p) => p.id === preset)?.label}</b>
            {preset === DEFAULT_PRESET && " (the default)"}
          </span>
        </div>
      </div>
    </section>
  );
}
