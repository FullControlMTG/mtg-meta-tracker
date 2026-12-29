// Links out to Scryfall, the one place every card in the app opens.

// Scryfall addresses a specific printing by set + collector number, which is what we
// resolve lists against. Undefined when either part is unknown (a card stored before
// printings were resolved), so the caller decides what to do without one.
export function scryfallCardUrl(c: {
  set_code?: string;
  collector_number?: string;
}): string | undefined {
  if (!c.set_code || !c.collector_number) return undefined;
  const set = encodeURIComponent(c.set_code);
  return `https://scryfall.com/card/${set}/${encodeURIComponent(c.collector_number)}`;
}

// An exact-name search (`!"…"`), for a card we know only by name.
export function scryfallSearchUrl(name: string): string {
  return `https://scryfall.com/search?q=${encodeURIComponent(`!"${name}"`)}`;
}
