import type {
  AnnouncementAudience,
  AnnouncementLocation,
  VisibleAnnouncement,
} from "./api";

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

// The viewer groups in enum order, with the checkbox label and the phrase a warning
// uses ("Dashboard isn't shown to logged-out visitors").
export const ANNOUNCEMENT_AUDIENCES = [
  { value: "logged_out", label: "Logged out", phrase: "logged-out visitors" },
  { value: "users", label: "Users", phrase: "users" },
  { value: "admins", label: "Admins", phrase: "admins" },
] as const satisfies readonly {
  value: AnnouncementAudience;
  label: string;
  phrase: string;
}[];

// The page types in enum order, with their labels.
export const ANNOUNCEMENT_LOCATIONS = [
  { value: "login", label: "Login" },
  { value: "home", label: "Home (logged out)" },
  { value: "dashboard", label: "Dashboard" },
  { value: "deck_pages", label: "Deck pages" },
  { value: "cube_pages", label: "Cube pages" },
  { value: "own_profile", label: "Own profile" },
  { value: "all_profiles", label: "All profiles" },
  { value: "inbox", label: "Inbox & invites" },
  { value: "settings", label: "Settings" },
] as const satisfies readonly { value: AnnouncementLocation; label: string }[];

// One-click audience sets for the editor. The admin list also names a set by its
// shortcut when it is exactly one of these.
export const AUDIENCE_SHORTCUTS = [
  { label: "Everyone", audiences: ["logged_out", "users", "admins"] },
  { label: "Signed in", audiences: ["users", "admins"] },
] as const satisfies readonly {
  label: string;
  audiences: readonly AnnouncementAudience[];
}[];

// Which groups can ever open a page of each type: login and the signed-out landing
// are logged-out only, and everything behind a session is signed-in only.
export const LOCATION_REACHABLE_BY: Record<AnnouncementLocation, AnnouncementAudience[]> = {
  login: ["logged_out"],
  home: ["logged_out"],
  dashboard: ["users", "admins"],
  deck_pages: ["logged_out", "users", "admins"],
  cube_pages: ["logged_out", "users", "admins"],
  own_profile: ["users", "admins"],
  all_profiles: ["logged_out", "users", "admins"],
  inbox: ["users", "admins"],
  settings: ["users", "admins"],
};

// The chosen locations that no chosen audience can reach, in the order given. The
// editor warns on these, and when it is every location the banner can never show.
export function unreachableLocations(
  audiences: readonly AnnouncementAudience[],
  locations: readonly AnnouncementLocation[],
): AnnouncementLocation[] {
  return locations.filter(
    (l) => !LOCATION_REACHABLE_BY[l].some((a) => audiences.includes(a)),
  );
}

// `picked` restricted to `all`'s values and put in `all`'s order: the server's
// normalization, so the editor sends and shows the sets the way they're stored.
export function inEnumOrder<T extends string>(
  all: readonly { value: T }[],
  picked: readonly T[],
): T[] {
  return all.map((x) => x.value).filter((v) => picked.includes(v));
}

const sameSet = (a: readonly string[], b: readonly string[]) =>
  a.length === b.length && a.every((x) => b.includes(x));

// "Everyone" or "Signed in" when the set is exactly a shortcut, else the group labels.
export function audiencesSummary(audiences: readonly AnnouncementAudience[]): string {
  const shortcut = AUDIENCE_SHORTCUTS.find((s) => sameSet(s.audiences, audiences));
  if (shortcut) return shortcut.label;
  return ANNOUNCEMENT_AUDIENCES.filter((x) => audiences.includes(x.value))
    .map((x) => x.label)
    .join(", ");
}

export function locationLabel(l: AnnouncementLocation): string {
  return ANNOUNCEMENT_LOCATIONS.find((x) => x.value === l)?.label ?? l;
}

// "All locations" when every one is ticked, else the labels in enum order.
export function locationsSummary(locations: readonly AnnouncementLocation[]): string {
  const all = ANNOUNCEMENT_LOCATIONS.map((x) => x.value);
  if (sameSet(all, locations)) return "All locations";
  return ANNOUNCEMENT_LOCATIONS.filter((x) => locations.includes(x.value))
    .map((x) => x.label)
    .join(", ");
}

// The server's limit is in characters (code points) after trimming, so count the same
// way: .length would count an emoji as two.
export const ANNOUNCEMENT_MAX_LEN = 2000;
export const announcementLength = (markdown: string) => Array.from(markdown.trim()).length;
