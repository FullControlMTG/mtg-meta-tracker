import type { Collection, CubeRole } from "@/lib/api";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { RoleBadge } from "@/components/RoleBadge";
import { Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./CollectionPicker.module.css";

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

// The deck form's collection picker: a select of the cubes not yet chosen, and the
// chosen ones as removable chips. Nothing chosen means a standalone deck. The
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
  if (options.length === 0) return null;

  const byId = new Map(options.map((o) => [o.cube.id, o]));
  const chosen = selected.flatMap((id) => byId.get(id) ?? []);
  const available = options.filter((o) => !selected.includes(o.cube.id));
  const allAdded = available.length === 0;

  return (
    <Stack gap="sm">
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
        <ul className={cx("chips", styles.chips)} aria-label="Selected collections">
          {chosen.map(({ cube, role }) => (
            <li key={cube.id} className={cx("chip", styles.chip)} title={cube.name}>
              <span className={cx("chip-name", styles.name)}>{cube.name}</span>
              {role && <RoleBadge role={role} />}
              <PrivacyBadge isPublic={cube.is_public} />
              <button
                type="button"
                className={styles.remove}
                aria-label={`Remove ${cube.name}`}
                onClick={() => onChange(removeCollection(selected, cube.id))}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </Stack>
  );
}
