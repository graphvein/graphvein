// The top bar's appearance button (variant B of the appearance
// mockups): one click moves to the next choice in the order System, Light,
// Dark; the tooltip and the accessible name say the current choice and the
// next one. The same choice is the Settings page's Appearance section
// (lib/themeChoice.ts).

import { Monitor, Moon, Sun } from "lucide-react";

import { Button } from "@/components/ui/button";
import { useTheme } from "@/hooks/useTheme";
import { THEME_CHOICES, type ThemeChoice } from "@/lib/themeChoice";

const ICONS = { system: Monitor, light: Sun, dark: Moon } as const;

/** nextChoice is the choice one click moves to. */
export function nextChoice(c: ThemeChoice): ThemeChoice {
  const i = THEME_CHOICES.findIndex((t) => t.id === c);
  return THEME_CHOICES[(i + 1) % THEME_CHOICES.length]?.id ?? "system";
}

function labelOf(c: ThemeChoice): string {
  return THEME_CHOICES.find((t) => t.id === c)?.label ?? c;
}

/** ThemeButton is the icon button; its icon shows the current choice. */
export function ThemeButton() {
  const theme = useTheme();
  const Icon = ICONS[theme.choice];
  const next = nextChoice(theme.choice);
  const now = theme.choice === "system" ? `System (${theme.applied} now)` : labelOf(theme.choice);
  const title = `Appearance: ${now}. Click for ${labelOf(next)}.`;
  return (
    <Button
      variant="ghost"
      size="icon"
      className="size-8 flex-none text-muted-foreground hover:text-foreground"
      title={title}
      aria-label={title}
      data-testid="theme-button"
      onClick={() => {
        theme.choose(next);
      }}
    >
      <Icon aria-hidden="true" />
    </Button>
  );
}
