import type { Collection, CubeRole } from "@/lib/api";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { RoleBadge } from "@/components/RoleBadge";

// A cube the deck can be filed under. `role` is absent for a cube the deck is already
// in that isn't one of the viewer's own — an admin editing someone else's deck — so it
// can still be kept or removed.
export interface CollectionOption {
  cube: Collection;
  role?: CubeRole;
}

// Picking the placeholder (value "") must not add an empty id.
function addCollection(selected: string[], id: string): string[] {
  return id === "" || selected.includes(id) ? selected : [...selected, id];
}

function removeCollection(selected: string[], id: string): string[] {
  return selected.filter((s) => s !== id);
}

// The Collections field of the deck form: a select of the cubes not yet chosen, and
// the chosen ones as removable chips. Nothing chosen means a standalone deck. The
// order of `selected` is the order they were added in, and the first one is the cube
// the backend resolves printings against, so it is preserved.
export function CollectionPicker({
  options,
  selected,
  onChange,
}: {
  options: CollectionOption[];
  selected: string[];
  onChange: (ids: string[]) => void;
}) {
  // Nothing to pick from: show nothing rather than an explanation.
  if (options.length === 0) return null;

  const byId = new Map(options.map((o) => [o.cube.id, o]));
  const chosen = selected.flatMap((id) => byId.get(id) ?? []);
  const available = options.filter((o) => !selected.includes(o.cube.id));
  const allAdded = available.length === 0;

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "0.5rem", marginTop: "0.25rem" }}>
      <select
        aria-label="Add collection"
        value=""
        disabled={allAdded}
        onChange={(e) => onChange(addCollection(selected, e.target.value))}
      >
        <option value="">{allAdded ? "All collections added" : "Add a collection…"}</option>
        {available.map(({ cube }) => (
          <option key={cube.id} value={cube.id}>
            {cube.name}
            {cube.is_public ? "" : " (private)"}
          </option>
        ))}
      </select>

      {chosen.length > 0 && (
        <ul
          className="chips"
          aria-label="Selected collections"
          style={{ listStyle: "none", margin: 0, padding: 0, maxWidth: "100%" }}
        >
          {chosen.map(({ cube, role }) => (
            <li
              key={cube.id}
              className="chip"
              style={{ gap: "0.35rem", padding: "0 0 0 8px", maxWidth: "100%", minWidth: 0 }}
            >
              <span
                className="chip-name"
                style={{ minWidth: 0, overflow: "hidden", textOverflow: "ellipsis" }}
              >
                {cube.name}
              </span>
              {role && <RoleBadge role={role} />}
              <PrivacyBadge isPublic={cube.is_public} />
              <button
                type="button"
                aria-label={`Remove ${cube.name}`}
                onClick={() => onChange(removeCollection(selected, cube.id))}
                // A 32px touch target that doesn't grow the chip: the negative block
                // margin hands the extra height back to the line.
                style={{
                  flex: "none",
                  width: 32,
                  height: 32,
                  margin: "-7px 0",
                  padding: 0,
                  border: "none",
                  borderRadius: 999,
                  background: "transparent",
                  color: "inherit",
                  font: "inherit",
                  fontSize: "1rem",
                  lineHeight: 1,
                  cursor: "pointer",
                }}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
