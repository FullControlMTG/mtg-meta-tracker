import Link from "next/link";
import type { Collection } from "@/lib/api";
import { cubePath } from "@/lib/cube";

// Why a deck shows up in a list: the cubes it is filed under, each linking to its
// cube, or a muted "Standalone" when it is filed under none. Tolerates a missing list
// so a listing from a backend that predates `collections` reads as standalone rather
// than crashing.
export function CollectionChips({ collections }: { collections?: Collection[] | null }) {
  if (!collections || collections.length === 0) {
    return <span className="chip chip-standalone">Standalone</span>;
  }
  return (
    <span className="chips">
      {collections.map((c) => (
        <Link
          key={c.id}
          href={cubePath(c.id)}
          className="chip"
          title={c.is_public ? undefined : "Private cube"}
        >
          {c.name}
          {!c.is_public && (
            <span className="chip-private" aria-label="private">
              {" "}
              ·&nbsp;private
            </span>
          )}
        </Link>
      ))}
    </span>
  );
}
