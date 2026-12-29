import Link from "next/link";
import type { Collection } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import styles from "./CollectionChips.module.css";

// Why a deck shows up in a list: the cubes it is filed under, each linking to its
// cube, or a muted "Standalone" when it is filed under none. Tolerates a missing list
// so a listing from a backend that predates `collections` reads as standalone rather
// than crashing.
//
// `max` caps the chips so a one-line row stays one line; the rest collapse into a
// "+N". `mobileMax` caps them further under 640px. Each width gets its own "+N",
// because one element can't carry a different count and aria-label per breakpoint.
export function CollectionChips({
  collections,
  max,
  mobileMax,
}: {
  collections?: Collection[] | null;
  max?: number;
  mobileMax?: number;
}) {
  if (!collections || collections.length === 0) {
    return <span className="chip chip-standalone">Standalone</span>;
  }
  const shown = Math.min(max ?? collections.length, collections.length);
  const mobileShown = Math.min(mobileMax ?? shown, shown);
  const hidden = collections.slice(shown);
  const mobileHidden = collections.slice(mobileShown);
  const sameCount = hidden.length === mobileHidden.length;
  return (
    <span className={`chips ${styles.chips}`}>
      {collections.slice(0, shown).map((c, i) => (
        <Link
          key={c.id}
          href={cubePath(c.id)}
          className={`chip ${styles.chip}${i < mobileShown ? "" : " hide-mobile"}`}
          // The name can truncate on a phone, so the full one is always in the title.
          title={c.is_public ? c.name : `${c.name} (private cube)`}
        >
          <span className={`chip-name ${styles.name}`}>{c.name}</span>
          {!c.is_public && (
            <span className="chip-private" aria-label="private">
              &nbsp;·&nbsp;private
            </span>
          )}
        </Link>
      ))}
      {hidden.length > 0 && (
        <MoreChip hidden={hidden} className={sameCount ? undefined : "hide-mobile"} />
      )}
      {!sameCount && <MoreChip hidden={mobileHidden} className="show-mobile" />}
    </span>
  );
}

function MoreChip({ hidden, className }: { hidden: Collection[]; className?: string }) {
  const names = hidden.map((c) => c.name).join(", ");
  return (
    <span
      className={["chip", "chip-more", className].filter(Boolean).join(" ")}
      title={names}
      aria-label={`and ${hidden.length} more: ${names}`}
    >
      +{hidden.length}
    </span>
  );
}
