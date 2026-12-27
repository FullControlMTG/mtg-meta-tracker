import type { VisibleAnnouncement } from "./api";

export const ANNOUNCEMENT_PRESETS = [
  { label: "Status", color: "#2e7d32" },
  { label: "Notice", color: "#f9a825" },
  { label: "Alert", color: "#c62828" },
] as const;

// WCAG relative luminance of a "#rrggbb" colour.
function luminance(hex: string): number {
  const n = parseInt(hex.replace("#", ""), 16);
  const channel = (c: number) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return (
    0.2126 * channel((n >> 16) & 0xff) +
    0.7152 * channel((n >> 8) & 0xff) +
    0.0722 * channel(n & 0xff)
  );
}

// Black or white, whichever has the higher WCAG contrast against the background, so
// any picker colour stays readable. An unparseable colour falls back to black.
export function announcementTextColor(bg: string): "#000000" | "#ffffff" {
  if (!/^#[0-9a-fA-F]{6}$/.test(bg)) return "#000000";
  const l = luminance(bg);
  const onBlack = (l + 0.05) / 0.05;
  const onWhite = 1.05 / (l + 0.05);
  return onBlack >= onWhite ? "#000000" : "#ffffff";
}

type DismissKey = Pick<VisibleAnnouncement, "id" | "revision">;

const dismissKey = (id: string) => `pws.announcement.dismissed.${id}`;

// The stored value is the revision that was dismissed, so an admin edit (which bumps
// the revision) shows the banner to everyone again. Storage can throw — private mode,
// quota, disabled cookies — and a banner is never worth a crash, so every access is
// guarded and a failure reads as "not dismissed".
export function isDismissed(a: DismissKey): boolean {
  try {
    return window.localStorage.getItem(dismissKey(a.id)) === String(a.revision);
  } catch {
    return false;
  }
}

export function dismiss(a: DismissKey): void {
  try {
    window.localStorage.setItem(dismissKey(a.id), String(a.revision));
  } catch {
    // The caller still hides the banner for this page view.
  }
}
