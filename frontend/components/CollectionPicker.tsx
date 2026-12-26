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

// The Collections multi-select of the deck form. Nothing checked means a standalone
// deck. The order of `selected` is the order the user checked them in, and the first
// one is the cube the backend resolves printings against, so it is preserved.
export function CollectionPicker({
  options,
  selected,
  onChange,
}: {
  options: CollectionOption[];
  selected: string[];
  onChange: (ids: string[]) => void;
}) {
  function toggle(id: string, on: boolean) {
    onChange(on ? [...selected, id] : selected.filter((s) => s !== id));
  }

  if (options.length === 0) {
    return (
      <p className="muted" style={{ margin: "0.25rem 0 0", fontSize: "0.85rem" }}>
        You aren&apos;t in any cubes yet, so this deck will be standalone.
      </p>
    );
  }
  return (
    <div
      role="group"
      aria-label="Collections"
      style={{ display: "flex", flexDirection: "column", gap: "0.35rem", marginTop: "0.25rem" }}
    >
      {options.map(({ cube, role }) => (
        <label
          key={cube.id}
          style={{ display: "flex", alignItems: "center", gap: "0.5rem", margin: 0, fontWeight: "normal" }}
        >
          <input
            type="checkbox"
            checked={selected.includes(cube.id)}
            onChange={(e) => toggle(cube.id, e.target.checked)}
            style={{ width: "auto", margin: 0 }}
          />
          <span>{cube.name}</span>
          {role && <RoleBadge role={role} />}
          <PrivacyBadge isPublic={cube.is_public} />
        </label>
      ))}
      <span className="muted" style={{ fontSize: "0.8rem" }}>
        {selected.length === 0
          ? "None selected — the deck is standalone."
          : `Filed under ${selected.length} ${selected.length === 1 ? "cube" : "cubes"}. Every card must be in each cube's pool.`}
      </span>
    </div>
  );
}
