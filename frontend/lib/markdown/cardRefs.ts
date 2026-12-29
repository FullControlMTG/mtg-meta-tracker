import type { Link, LinkReference, Nodes, PhrasingContent, Root, Text } from "mdast";
import type { CardRef } from "@/lib/api";
import { scryfallCardUrl, scryfallSearchUrl } from "@/lib/scryfall";

// `[[Card Name]]` references in deck text. The backend parses the same syntax
// (backend/internal/decklist/cardrefs.go ParseCardRefs) and resolves each ref_key to a
// card; the two sides must agree on what a reference is and on its key.

// The text between the brackets: no bracket or newline, 1–150 code points once trimmed.
// Anything else — `[[a]b]]`, `[[ ]]`, a name split over lines — stays literal text.
const REF = /\[\[([^[\]\r\n]+)\]\]/g;
const MAX_NAME_LEN = 150;

// The ref_key: trimmed, internal whitespace runs collapsed to one space, lower-cased.
// Must match the backend's normalisation, or a resolved reference renders unresolved.
export function cardRefKey(name: string): string {
  return name.trim().replace(/\s+/g, " ").toLowerCase();
}

function refName(inner: string): string | null {
  const name = inner.trim();
  const len = Array.from(name).length;
  return len >= 1 && len <= MAX_NAME_LEN ? name : null;
}

// A reference becomes an <a> marked `data-card-ref`, which Markdown's link component
// renders as a CardRefLink. The href goes through react-markdown's URL sanitizer like any
// other. A resolved one shows the canonical name and carries the card id for the hover
// image; an unresolved one shows the name as written and searches Scryfall for it.
function refNode(name: string, ref: CardRef | undefined): PhrasingContent {
  const label = ref ? ref.name : name;
  const href = (ref && scryfallCardUrl(ref)) ?? scryfallSearchUrl(label);
  const properties: Record<string, string | boolean> = { href, dataCardRef: true };
  if (ref) properties.dataCardId = ref.card_id;
  // mdast has no card-reference type; an unknown node with hName/hProperties/hChildren
  // is turned into exactly that hast element by mdast-util-to-hast.
  return {
    type: "cardRef",
    data: {
      hName: "a",
      hProperties: properties,
      hChildren: [{ type: "text", value: label }],
    },
  } as unknown as PhrasingContent;
}

function splitText(node: Text, refs: Map<string, CardRef>): PhrasingContent[] | null {
  const out: PhrasingContent[] = [];
  let last = 0;
  for (const m of node.value.matchAll(REF)) {
    const name = refName(m[1]);
    if (name === null) continue;
    const at = m.index ?? 0;
    if (at > last) out.push({ type: "text", value: node.value.slice(last, at) });
    out.push(refNode(name, refs.get(cardRefKey(name))));
    last = at + m[0].length;
  }
  if (out.length === 0) return null;
  if (last < node.value.length) out.push({ type: "text", value: node.value.slice(last) });
  return out;
}

// Only text nodes are scanned: inline code and code blocks are their own node types, so
// a reference there stays literal for free. Link text is skipped too — a reference
// inside a link would nest one link in another.
function walk(parent: Nodes, refs: Map<string, CardRef>) {
  if (!("children" in parent)) return;
  const children = parent.children as Nodes[];
  for (let i = 0; i < children.length; i++) {
    const child = children[i];
    if (child.type === "text") {
      const parts = splitText(child, refs);
      if (parts) {
        children.splice(i, 1, ...parts);
        i += parts.length - 1;
      }
    } else if (!isLink(child)) {
      walk(child, refs);
    }
  }
}

const isLink = (n: Nodes): n is Link | LinkReference =>
  n.type === "link" || n.type === "linkReference";

// The remark plugin. `cardRefs` are the deck's resolved references; any reference
// without a matching entry renders unresolved.
export function remarkCardRefs(cardRefs: readonly CardRef[] = []) {
  const refs = new Map(cardRefs.map((r) => [r.key, r]));
  return () => (tree: Root) => walk(tree, refs);
}
