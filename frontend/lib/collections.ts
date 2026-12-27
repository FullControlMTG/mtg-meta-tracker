// The kinds of collection a user can create. This list is the one place a new type is
// added; the create form reads its label, its one-line description (shown under the
// Type select) and whether it takes invites from here, so a type without members (no
// invites) needs no form changes.
export type CollectionType = "cube";

export interface CollectionTypeInfo {
  key: CollectionType;
  label: string;
  description: string;
  invites: boolean;
}

export const COLLECTION_TYPES: CollectionTypeInfo[] = [
  {
    key: "cube",
    label: "Cube",
    description: "A collection of cards you draft decks from.",
    invites: true,
  },
];

export const DEFAULT_COLLECTION_TYPE: CollectionType = "cube";

// A ?type= value from the URL: anything not a known key (missing, repeated, a typo, a
// type since removed) falls back to the default rather than erroring.
export function parseCollectionType(v: string | string[] | undefined): CollectionType {
  const raw = Array.isArray(v) ? v[0] : v;
  const hit = COLLECTION_TYPES.find((t) => t.key === raw);
  return hit ? hit.key : DEFAULT_COLLECTION_TYPE;
}
