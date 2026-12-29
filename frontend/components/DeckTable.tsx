"use client";

import Link from "next/link";
import { useDeferredValue, useEffect, useMemo, useState, type ReactNode } from "react";
import { CollectionChips } from "@/components/CollectionChips";
import { ColorPips } from "@/components/ColorPips";
import { DeckFilterBar } from "@/components/DeckFilterBar";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { SortHeader } from "@/components/SortHeader";
import type { DecklistListItem } from "@/lib/api";
import { compareIdentity } from "@/lib/colors";
import { compileQuery, filterDecks } from "@/lib/deckQuery";
import { fmtDate, isoDay, pct } from "@/lib/format";
import { useTableSort, type Sort, type SortColumn } from "@/lib/tableSort";
import { cx } from "@/lib/cx";
import { Cluster, Stack } from "@/components/layout";
import styles from "./DeckTable.module.css";

// A record belongs to a deck's collections. A standalone deck keeps any stored W-L, but
// it is hidden: shown as a blank and sorted like a deck with no games.
const isStandalone = (d: DecklistListItem) => !d.collections?.length;

const byName = (a: DecklistListItem, b: DecklistListItem) =>
  a.decklist.name.localeCompare(b.decklist.name, undefined, { sensitivity: "base" });

const byTime = (a: string, b: string) => Date.parse(a) - Date.parse(b);

// See lib/tableSort.ts for the rules these obey: comparators ascending, blanks last,
// numeric columns descending on the first click.
const COLUMNS: SortColumn<DecklistListItem>[] = [
  { key: "name", label: "Deck", compare: byName },
  {
    key: "colors",
    label: "Colors",
    compare: (a, b) => compareIdentity(a.decklist.color_identity, b.decklist.color_identity),
  },
  {
    key: "played",
    label: "Played",
    // Not a number, but read newest-first like one, so the first click points down.
    // ISO days sort correctly as plain strings, which is why they are compared as such.
    // Only limited and collection decks carry a play date; the rest sink either way.
    descFirst: true,
    unknown: (d) => !d.decklist.played_at,
    compare: (a, b) => isoDay(a.decklist.played_at).localeCompare(isoDay(b.decklist.played_at)),
  },
  {
    key: "created",
    label: "Created",
    descFirst: true,
    // Full timestamps, parsed rather than string-compared: two decks made on the same
    // day still order by the minute, and a fractional second can't misorder them.
    compare: (a, b) => byTime(a.decklist.created_at, b.decklist.created_at),
  },
  {
    key: "updated",
    label: "Updated",
    descFirst: true,
    compare: (a, b) => byTime(a.decklist.updated_at, b.decklist.updated_at),
  },
  {
    key: "record",
    label: "Record",
    num: true,
    descFirst: true,
    // Fewest wins first, and among equal wins the most losses first — so reversed (the
    // default click) this reads most wins, then fewest losses. Draws are not collected,
    // so the chain ends there. A standalone deck's record is hidden, so it sinks.
    unknown: isStandalone,
    compare: (a, b) =>
      a.decklist.wins - b.decklist.wins || b.decklist.losses - a.decklist.losses,
  },
  {
    key: "winrate",
    label: "Winrate",
    num: true,
    descFirst: true,
    // A deck that has played no games, or whose record is hidden (standalone), has no
    // winrate to rank — `unknown` sinks it, so the ?? 0 here is never reached with a blank.
    unknown: (d) => isStandalone(d) || d.decklist.winrate == null,
    compare: (a, b) => (a.decklist.winrate ?? 0) - (b.decklist.winrate ?? 0),
  },
];

// Archetype is a sortable column, added only where asked (the cube deck list). Blanks
// sink via `unknown`, so an unlabelled deck sorts to the bottom either direction.
const ARCHETYPE_COLUMN: SortColumn<DecklistListItem> = {
  key: "archetype",
  label: "Archetype",
  unknown: (d) => !d.decklist.archetype,
  compare: (a, b) =>
    (a.decklist.archetype ?? "").localeCompare(b.decklist.archetype ?? "", undefined, {
      sensitivity: "base",
    }),
};

// Collections is the answer to "why is this deck in my list": the cubes it is filed
// under, or Standalone. Sorted by the first cube's name, standalone decks last.
const COLLECTIONS_COLUMN: SortColumn<DecklistListItem> = {
  key: "collections",
  label: "Collections",
  unknown: (d) => !d.collections?.length,
  compare: (a, b) =>
    (a.collections?.[0]?.name ?? "").localeCompare(b.collections?.[0]?.name ?? "", undefined, {
      sensitivity: "base",
    }),
};

// Dropped under 640px, header and cells alike (.hide-mobile). Each stays reachable on
// the deck's own page, which every row links to.
const MOBILE_HIDDEN = new Set([
  "played",
  "created",
  "updated",
  "archetype",
  "collections",
  "record",
]);
const mobileClass = (key: string) => (MOBILE_HIDDEN.has(key) ? "hide-mobile" : undefined);

// A sort named in a URL (`?sort=record&dir=desc`), which is how a stat elsewhere in the
// app links to the view that explains it. An unknown column is dropped rather than
// honoured as a dead sort key: the server's own order is the honest fallback.
function parseSort(columns: SortColumn<DecklistListItem>[], key?: string, dir?: string): Sort | null {
  const col = columns.find((c) => c.key === key);
  if (!col) return null;
  // No direction named: take the one a first click on that header would give.
  const fallback = col.descFirst ? "desc" : "asc";
  return { key: col.key, dir: dir === "asc" || dir === "desc" ? dir : fallback };
}

export function DeckTable({
  decks,
  showArchetype = false,
  showOwner = false,
  showCollections = false,
  showPrivacy = false,
  heading,
  actions,
  filterable = true,
  initialQuery = "",
  initialSort,
  syncUrl = false,
  emptyMessage = "No decklists yet.",
}: {
  decks: DecklistListItem[];
  // Show the Archetype column (a cube deck list). Off on a single-player profile.
  showArchetype?: boolean;
  // Show each deck's owner in small text by its name. On for a cube list where decks
  // have different owners; off on a profile, where they're all the same person.
  showOwner?: boolean;
  // Show the Collections column (a user's own deck list, where decks come from many
  // cubes or none). Off in a cube's list, where every deck is in that cube.
  showCollections?: boolean;
  // Mark private decks with a badge by their name. Off in a cube's list, whose
  // privacy the cube's own badge already speaks for.
  showPrivacy?: boolean;
  // The page's own title and buttons, hosted in the table's toolbar so the Filter
  // button costs no vertical space of its own — it joins a row that already exists.
  heading?: ReactNode;
  actions?: ReactNode;
  filterable?: boolean;
  // A query and a sort the page was linked with. A non-empty query opens the panel:
  // a list that arrives already filtered has to show what filtered it.
  initialQuery?: string;
  // The ?sort / ?dir params, unvalidated — see parseSort.
  initialSort?: { key?: string; dir?: string };
  // Mirror the live query and sort back into the address bar, so the view a filter
  // produced is a link. Off where the URL is not the deck list's own (a profile page).
  syncUrl?: boolean;
  emptyMessage?: string;
}) {
  const [query, setQuery] = useState(initialQuery);
  const [open, setOpen] = useState(initialQuery.trim() !== "");
  // Typing stays responsive while the table re-sorts behind it.
  const deferred = useDeferredValue(query);

  const compiled = useMemo(() => compileQuery(deferred), [deferred]);
  const matches = useMemo(
    () => (filterable ? filterDecks(decks, compiled) : decks),
    [decks, compiled, filterable],
  );

  // Archetype and Collections slot in after Colors when asked for; the body renders
  // their <td>s in the same positions so headers and cells stay aligned.
  const columns = useMemo(() => {
    const extra = [
      ...(showArchetype ? [ARCHETYPE_COLUMN] : []),
      ...(showCollections ? [COLLECTIONS_COLUMN] : []),
    ];
    const i = COLUMNS.findIndex((c) => c.key === "colors");
    return [...COLUMNS.slice(0, i + 1), ...extra, ...COLUMNS.slice(i + 1)];
  }, [showArchetype, showCollections]);

  // No initial sort unless one was asked for: the server returns most recently created
  // first, which is the default view — and matches what the Created column would give
  // on one click.
  const { rows, sort, toggle } = useTableSort(matches, columns, {
    initial: parseSort(columns, initialSort?.key, initialSort?.dir),
    tiebreak: byName,
  });

  // replaceState rather than a router push: the query is client-side state over a list
  // the page already has, so re-running the server component would fetch the same
  // payload again to render the same rows.
  useEffect(() => {
    if (!syncUrl) return;
    const url = new URL(window.location.href);
    const q = deferred.trim();
    if (q) url.searchParams.set("q", q);
    else url.searchParams.delete("q");
    if (sort) {
      url.searchParams.set("sort", sort.key);
      url.searchParams.set("dir", sort.dir);
    } else {
      url.searchParams.delete("sort");
      url.searchParams.delete("dir");
    }
    window.history.replaceState(null, "", url);
  }, [syncUrl, deferred, sort]);

  // Nothing to narrow: a Filter button over an empty list is a button that can only
  // disappoint. The toolbar stays, because its heading and buttons are the page's.
  const showFilter = filterable && decks.length > 0;

  const toolbar = (heading || actions || showFilter) && (
    <Cluster justify="between" align="baseline" gap="md" className={styles.toolbar}>
      {heading}
      <Cluster>
        {showFilter && (
          <button
            type="button"
            className={`ghost-button${compiled.active ? " active" : ""}`}
            aria-expanded={open}
            aria-controls="deck-filter"
            onClick={() => setOpen((v) => !v)}
          >
            {/* A funnel, drawn rather than borrowed: there is no icon set here, and a
                glyph that renders as a box on one platform is worse than 40 bytes. */}
            <svg width="11" height="11" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
              <path d="M1 2h14L9.5 8.4V14L6.5 12.2V8.4z" fill="currentColor" />
            </svg>
            Filter
            {compiled.active && <span className="ghost-count">{matches.length}</span>}
          </button>
        )}
        {actions}
      </Cluster>
    </Cluster>
  );

  return (
    <Stack>
      {toolbar}
      {showFilter && open && (
        <DeckFilterBar
          query={query}
          onQuery={setQuery}
          compiled={compiled}
          matched={matches.length}
          total={decks.length}
        />
      )}

      {rows.length === 0 ? (
        // An empty list and an empty result are different facts. Say which one it is,
        // so a filter that matches nothing does not read as a playgroup with no decks.
        <p className="muted">{compiled.active ? "No decks match this filter." : emptyMessage}</p>
      ) : (
        // Scrolls inside its card and never widens the page, in whatever container
        // holds it (a cube tab, a profile column).
        <div className={cx("card", styles.scroll)}>
          <table className="table-dense">
            <thead>
              <tr>
                {columns.map((col) => (
                  <SortHeader
                    key={col.key}
                    col={col}
                    sort={sort}
                    onSort={toggle}
                    className={mobileClass(col.key)}
                  />
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((item) => {
                const d = item.decklist;
                const showRecord = !isStandalone(item);
                return (
                <tr key={d.id}>
                  <td className="cell-truncate cell-fill" title={d.name}>
                    {/* Only the name and owner truncate; an ellipsis on the cell itself
                        would cut off the private badge with a long name. */}
                    <div className={styles.nameCell}>
                      <Link href={`/decks/${d.id}`} className={styles.truncate}>
                        {d.name}
                      </Link>
                      {showPrivacy && !d.is_public && (
                        <span className={styles.fixed}>
                          <PrivacyBadge isPublic={false} />
                        </span>
                      )}
                      {showOwner && item.user && (
                        <span className={cx("muted", "hide-mobile", styles.truncate, styles.owner)}>
                          {item.user.display_name}
                        </span>
                      )}
                    </div>
                  </td>
                  <td>
                    <ColorPips bits={d.color_identity} splash={d.splash_colors} showCode dense />
                  </td>
                  {showArchetype && <td className="hide-mobile">{d.archetype ?? "—"}</td>}
                  {showCollections && (
                    <td className="hide-mobile">
                      <CollectionChips collections={item.collections} max={2} />
                    </td>
                  )}
                  <td className="hide-mobile">{fmtDate(d.played_at)}</td>
                  <td className="hide-mobile">{fmtDate(d.created_at)}</td>
                  <td className="hide-mobile">{fmtDate(d.updated_at)}</td>
                  <td className="num hide-mobile">
                    {showRecord && d.games_played > 0 ? `${d.wins}-${d.losses}` : "—"}
                  </td>
                  <td className="num">{showRecord ? pct(d.winrate) : "—"}</td>
                </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </Stack>
  );
}
