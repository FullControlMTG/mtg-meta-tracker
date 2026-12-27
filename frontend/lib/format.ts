export function pct(v: number | null | undefined, digits = 1): string {
  if (v === null || v === undefined) return "—";
  return (v * 100).toFixed(digits) + "%";
}

// "1 deck", "12 decks": a count and its noun, for nouns that take a plain "s".
export function plural(n: number, noun: string): string {
  return `${n} ${noun}${n === 1 ? "" : "s"}`;
}

export function num(v: number | null | undefined, digits = 2): string {
  if (v === null || v === undefined) return "—";
  return v.toFixed(digits);
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

// The calendar day out of an API date, which arrives as "2026-07-24T00:00:00Z" — a DATE
// column, so the midnight is filler and only the day means anything.
//
// Read off the string rather than through `new Date`: that midnight is UTC, so a browser
// west of Greenwich renders the day before, and the month names are fixed rather than
// locale-dependent so the server and the client agree and the markup rehydrates.
export function isoDay(v: string | null | undefined): string {
  return v ? v.slice(0, 10) : "";
}

export function fmtDate(v: string | null | undefined): string {
  const day = isoDay(v);
  const [y, m, d] = day.split("-");
  const month = MONTHS[Number(m) - 1];
  if (!month || !y || !d) return "—";
  return `${month} ${Number(d)}, ${y}`;
}

// How long ago a timestamp was, coarsely: "just now", "5m ago", "3h ago", "2d ago", and
// past a month the calendar date. For "last updated" lines, where the exact minute is
// noise. Client-rendered only: the answer depends on the clock, so a server render
// would not rehydrate.
export function relativeTime(v: string | null | undefined, now: number = Date.now()): string {
  if (!v) return "—";
  const t = Date.parse(v);
  if (Number.isNaN(t)) return "—";
  const mins = Math.floor((now - t) / 60_000);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d ago`;
  return fmtDate(v);
}
