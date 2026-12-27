// The game formats a deck can be tagged with, in display order. A hand-kept mirror of
// `Formats` in backend/internal/domain/formats.go, which is the source of truth: the
// server rejects anything else, so add or rename a format there first.

export const FORMATS: { value: string; label: string }[] = [
  { value: "standard", label: "Standard" },
  { value: "pioneer", label: "Pioneer" },
  { value: "modern", label: "Modern" },
  { value: "legacy", label: "Legacy" },
  { value: "vintage", label: "Vintage" },
  { value: "pauper", label: "Pauper" },
  { value: "commander", label: "Commander" },
  { value: "brawl", label: "Brawl" },
  { value: "historic", label: "Historic" },
  { value: "timeless", label: "Timeless" },
  { value: "oathbreaker", label: "Oathbreaker" },
  { value: "limited", label: "Limited" },
  { value: "other", label: "Other" },
];

// What a new deck starts as, matching the column default.
export const DEFAULT_FORMAT = "limited";

export function isKnownFormat(value: string | null | undefined): boolean {
  return FORMATS.some((f) => f.value === value);
}

// The list's label, or the raw value for a deck stored with a format we no longer
// offer, so it still reads as something rather than vanishing.
export function formatLabel(value: string | null | undefined): string {
  if (!value) return "";
  return FORMATS.find((f) => f.value === value)?.label ?? value;
}
