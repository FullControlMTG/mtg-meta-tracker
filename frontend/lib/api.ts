// Fetch helpers. Server components hit the backend origin directly; client
// components use the same-origin /api rewrite so the session cookie is sent.

import type { Archetype } from "./decklist";

function base(): string {
  if (typeof window === "undefined") {
    return process.env.BACKEND_ORIGIN ?? "http://localhost:8080";
  }
  return "";
}

// A revalidate of 0 means never cache. The index pages render per request and must
// reflect the live database: an ISR entry there would be built during `next build`,
// where the backend is unreachable, and the resulting empty page would be served
// until the window expired.
function cacheOpts(revalidate: number): RequestInit {
  return revalidate === 0 ? { cache: "no-store" } : { next: { revalidate } };
}

// forwardedHeaders passes the incoming request's cookies through on server-side
// fetches. Server components run in the Next.js process, not the browser, so the
// cross-origin fetch to the Go backend has no cookies of its own — every
// SSR-rendered authenticated page would 401 without this. In the browser the
// cookie is attached automatically for the same-origin /api path, so we return
// undefined and let the platform do it.
//
// A per-request fetch that carries a cookie must also opt out of Next's shared
// ISR cache, otherwise one user's rendered page would be served to another.
// This is why cookies() being called also forces the fetch into no-store mode
// for that request. Downstream we merge those two headers/cache concerns via
// serverFetchOpts below.
async function serverFetchOpts(revalidate: number): Promise<RequestInit> {
  if (typeof window !== "undefined") return cacheOpts(revalidate);
  // Dynamic import so this file remains importable from client components
  // (next/headers throws if imported into a client bundle).
  const { cookies } = await import("next/headers");
  const jar = cookies().toString();
  // A request that carries a cookie is per-user by definition; ISR is unsafe
  // for it, so we always use no-store here rather than the caller's revalidate.
  return jar
    ? { cache: "no-store", headers: { cookie: jar } }
    : cacheOpts(revalidate);
}

// When the backend says the caller has no session on a server-rendered page,
// the page cannot render. Bounce to the landing rather than surface a 500
// error boundary or drop the visitor straight into a login form — the
// landing frames the app first, with Sign in in its header. On the
// client we do nothing here: a background poll that suddenly 401s should
// not yank the user out of what they were doing, and /auth/me specifically
// expects a 401 to mean "logged out" rather than "please log in right now."
// The client-side callers already handle null / throw themselves.
async function redirectToLandingIfServer(): Promise<void> {
  if (typeof window !== "undefined") return;
  const { redirect } = await import("next/navigation");
  redirect("/");
}

export async function apiGet<T>(path: string, revalidate = 60): Promise<T> {
  const opts = await serverFetchOpts(revalidate);
  const res = await fetch(base() + "/api" + path, opts);
  if (res.status === 401) await redirectToLandingIfServer();
  if (!res.ok) throw new ApiError(res.status, `GET ${path}: ${res.status}`);
  return res.json() as Promise<T>;
}

// apiGetOptional returns null on any non-2xx (e.g. 404 when no analytics yet) or
// when the backend is unreachable (e.g. during a build with no server running).
// On the server a 401 is turned into a landing-page redirect first, so an SSR
// page that requires auth never renders empty for an anonymous visitor; on
// the client 401 stays null (SessionProvider polls /auth/me precisely to
// observe that state).
export async function apiGetOptional<T>(path: string, revalidate = 60): Promise<T | null> {
  let res: Response;
  try {
    const opts = await serverFetchOpts(revalidate);
    res = await fetch(base() + "/api" + path, opts);
  } catch (e) {
    // A page that renders empty because the backend was down is indistinguishable
    // from one that renders empty because there is no data. Leave a trace.
    console.warn(`GET ${path}: backend unreachable`, e);
    return null;
  }
  if (res.status === 401) await redirectToLandingIfServer();
  if (!res.ok) return null;
  return (await res.json()) as T;
}

// apiGetPublic is a server-side GET as a signed-out visitor: it never forwards the
// caller's cookies and never redirects, and any non-2xx or network error is null.
// Share metadata and preview images use it so a link preview shows only what a
// crawler could see — never a private deck its owner happened to unfurl — and so
// the response is safe to keep in the ISR cache shared by every visitor.
export async function apiGetPublic<T>(path: string, revalidate = 300): Promise<T | null> {
  try {
    const res = await fetch(base() + "/api" + path, cacheOpts(revalidate));
    if (!res.ok) return null;
    return (await res.json()) as T;
  } catch (e) {
    console.warn(`GET ${path} (public): backend unreachable`, e);
    return null;
  }
}

// apiGetNoStore is a client-only GET that skips caching and sends the session
// cookie — for polling authenticated, fast-changing endpoints (e.g. sync status)
// where apiGet's ISR caching and cookie-less fetch are both wrong.
export async function apiGetNoStore<T>(path: string): Promise<T> {
  const res = await fetch("/api" + path, { credentials: "include", cache: "no-store" });
  if (!res.ok) throw new ApiError(res.status, `GET ${path}: ${res.status}`);
  return res.json() as Promise<T>;
}

// --- errors ---

// The structured error codes of the parent contract (§C3). A legacy `{error}` response
// has no code, so `code` stays optional and callers fall back to `message`.
export type ApiErrorCode =
  | "privacy_conflict"
  | "confirm_required"
  | "not_in_pool"
  | "not_member"
  | "pin_limit"
  | "pin_invalid"
  | "invalid_field";

export type PrivacyConflict =
  | { kind: "private_collection"; cube_id: string; cube_name: string }
  | { kind: "pinned" };
export interface PrivacyConflictDetails {
  conflicts: PrivacyConflict[];
}
// What making a cube private would do, or did. The same shape comes back as the
// 409 confirm_required dry run and as the impact of the confirmed change.
export interface VisibilityImpact {
  decks: { id: string; name: string; owner_username: string }[];
  deck_pins_removed: number;
  cube_pins_removed: number;
  users_notified: number;
}
export interface ConfirmRequiredDetails {
  impact: VisibilityImpact;
}
export interface PoolViolation {
  name: string;
  reason: "missing" | "quantity" | "unresolved";
  requested?: number;
  available?: number;
}
export interface NotInPoolDetails {
  cube_id: string;
  cube_name: string;
  cards: PoolViolation[];
}
export interface NotMemberDetails {
  cube_id: string;
}
export interface PinLimitDetails {
  max_decks: number;
  max_cubes: number;
}
export interface PinInvalidDetails {
  id: string;
  kind: "deck" | "cube";
  reason: "not_found" | "not_owner" | "not_member" | "private";
}
export interface InvalidFieldDetails {
  field: string;
  reason: string;
}

// ApiError is what every helper here throws on a non-2xx. It extends Error, so the
// existing `e instanceof Error ? e.message : e` callers keep showing the server's
// message unchanged; new callers can branch on `code` and read `details`.
export class ApiError extends Error {
  readonly status: number;
  readonly code?: ApiErrorCode | string;
  readonly details?: unknown;

  constructor(status: number, message: string, code?: string, details?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

// apiErrorFrom reads the §C3 body off a failed response. A body that isn't JSON (a
// proxy's HTML error page, an empty 502) keeps the fallback message.
async function apiErrorFrom(res: Response, fallback: string): Promise<ApiError> {
  try {
    const j = await res.json();
    if (j && typeof j === "object") {
      const msg = typeof j.error === "string" && j.error ? j.error : fallback;
      const code = typeof j.code === "string" ? j.code : undefined;
      return new ApiError(res.status, msg, code, j.details);
    }
  } catch {
    // not JSON
  }
  return new ApiError(res.status, fallback);
}

export function isApiError(e: unknown, code?: ApiErrorCode): e is ApiError {
  return e instanceof ApiError && (code === undefined || e.code === code);
}

async function mutate<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch("/api" + path, {
    method,
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) throw await apiErrorFrom(res, `${method} ${path}: ${res.status}`);
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export const apiPost = <T>(path: string, body?: unknown) => mutate<T>("POST", path, body);
export const apiPatch = <T>(path: string, body?: unknown) => mutate<T>("PATCH", path, body);
export const apiDelete = <T>(path: string) => mutate<T>("DELETE", path);
export const apiPut = <T>(path: string, body?: unknown) => mutate<T>("PUT", path, body);

// --- shared types (mirror the Go JSON views) ---

export interface Cube {
  id: string;
  name: string;
  owner_id?: string; // null only for an orphaned cube (owner deleted)
  moxfield_public_id?: string;
  description?: string;
  card_list?: string;
  // The tag that files a deck under this cube.
  deck_tag: string;
  last_synced_at?: string;
  // Public cubes are readable by anyone, signed out included; private ones by
  // members and admins only.
  is_public: boolean;
  // Bumped by cube edits, syncs, combo and membership changes, and any change to a
  // deck filed under the cube — never by an analytics recompute.
  updated_at: string;
  // The owner's 0–3 picked art cards, in pick order; the manage page's current picks.
  featured_card_ids: string[];
}
// A pending invite as the invitee's dashboard and the owner's members panel see it.
export interface CubeInvite {
  id: string;
  cube_id: string;
  cube_name: string;
  invitee_id: string;
  invitee_name: string;
  invited_by?: string;
  created_at: string;
}
// A cube a deck is filed under, as deck listings and the deck view carry it.
export interface Collection {
  id: string;
  name: string;
  is_public: boolean;
}
// A deck's or cube's engagement, as every listing and detail view carries it. A view is
// one signed-in non-owner who has opened it; `starred` is the caller's own star, false
// when signed out.
export interface Engagement {
  view_count: number;
  star_count: number;
  starred: boolean;
}
export interface CubeView extends Engagement {
  cube: Cube;
  // Copies in the pool, and the distinct printings behind them. Equal for a
  // singleton cube; a themed cube can run many copies of one card.
  card_count: number;
  unique_count: number;
  cover_card_ids: string[];
  // The caller's role in this cube, on the single-cube view only. Absent when signed
  // out, for a non-member (a site admin included), and from a backend that predates
  // cube admins — lib/cubeRole.ts falls back to owner_id then.
  viewer_role?: CubeRole;
}
// Live progress of the admin "Sync Scryfall images" action (mirrors the Go
// store.CubeSyncProgress row). "none" is returned for a never-synced cube.
export interface CubeSyncStatus {
  status: "none" | "queued" | "resolving" | "downloading" | "done" | "failed";
  cards_total?: number;
  images_total?: number;
  images_done?: number;
  images_failed?: number;
  error?: string | null;
  // Names from the pasted list that Scryfall could not resolve. They are absent
  // from the pool, so the admin page must show them.
  unresolved?: string[];
  started_at?: string;
  finished_at?: string | null;
}
export interface CubeCard {
  card_id: string;
  card_name: string;
  slug: string;
  mana_cost?: string;
  cmc?: number;
  type_line?: string;
  color_identity: number;
  group_colors: number;
  // Copies in the pool. Usually 1 — a cube is normally singleton — but a themed
  // cube can run 150 of something, and CardFan badges anything above 1.
  quantity: number;
  image_normal?: string;
  image_art_crop?: string;
  // The exact printing — addresses the card on Scryfall.
  set_code?: string;
  collector_number?: string;
}

export interface Decklist {
  id: string;
  // The cube whose tag the deck carries; absent once that cube is deleted.
  // Deprecated: derived from tags, kept for old callers. Read `collections` instead.
  cube_id?: string;
  is_public: boolean;
  // One of lib/formats.ts, or an older off-list value the server kept as stored.
  format: string;
  // Every collection the deck is filed under; a cube's is its deck_tag.
  tags: string[];
  user_id: string;
  name: string;
  // Inline markdown, at most 256 characters. Omitted when blank.
  description?: string;
  // Block markdown, at most 5000 characters. Only on the detail read and the
  // create/update responses (listings don't select it); omitted when blank.
  primer?: string;
  color_identity: number;
  // The colors the deck only splashes (under 10% of its nonlands). Disjoint from
  // color_identity, and left out of the meta's color analytics.
  splash_colors: number;
  archetype?: Archetype;
  source_url?: string;
  decklist_raw: string;
  card_count: number;
  status: string;
  // The day the deck was played, or null. Optional, and only asked for on collection
  // or limited decks. Served as an RFC3339 timestamp whose time is a meaningless
  // midnight UTC, so read the calendar day off the string (see lib/format.ts) rather
  // than through Date.
  played_at: string | null;
  games_played: number;
  wins: number;
  losses: number;
  event_name?: string;
  record_updated_at?: string;
  winrate?: number;
  created_at: string;
  updated_at: string;
}
export interface DecklistCard {
  card_id?: string;
  card_name: string;
  // Absent for an unresolved card — there is no cards row, so nothing to link to.
  slug?: string;
  quantity: number;
  is_resolved: boolean;
  board: string;
  image_art_crop?: string;
  image_normal?: string;
  cmc?: number;
  type_line?: string;
  color_identity?: number;
  group_colors?: number;
  // The exact printing — addresses the card on Scryfall.
  set_code?: string;
  collector_number?: string;
}
// One card of a combo, at the printing the admin configured it from. The field
// names mirror DecklistCard/CubeCard so a piece renders through the same card
// components as the rest of the app.
export interface ComboPiece {
  card_id: string;
  card_name: string;
  slug: string;
  image_normal?: string;
  set_code?: string;
  collector_number?: string;
  color_identity: number;
}
// A named set of cards an admin has registered as a combo for a cube. A deck
// reports it when its main board plays every piece; the match is computed on
// read, so editing a definition changes every deck's answer at once.
export interface Combo {
  id: string;
  cube_id: string;
  name: string;
  description?: string;
  cards: ComboPiece[];
}

// The server's own calendar day, in the playgroup's timezone. A date picker opens on
// it so the form and the backend's default agree — the browser's today is its own
// timezone's, which is a different day for anyone travelling.
export interface Today {
  date: string;
  timezone: string;
}
export interface PublicUser {
  id: string;
  username: string;
  display_name: string;
  bio?: string;
  // A preset key from lib/avatars; absent means the default avatar.
  avatar?: string;
  role: string;
  created_at?: string;
}
export interface DecklistListItem extends Engagement {
  decklist: Decklist;
  color_string: string;
  // Owner and cube, denormalized onto the listing so the deck table can filter on
  // them (lib/deckQuery.ts) — `user:` and `cube:` have nothing to match against the
  // bare ids on the decklist. Absent for a deck whose owner or cube has been deleted.
  user?: PublicUser;
  cube_name?: string;
  // The cubes the deck is filed under that the caller can read, oldest first. Empty
  // for a standalone deck.
  collections: Collection[];
  // 0–3 Scryfall ids for the tile's art (CardArtBackground), in render order: the
  // owner's featured picks, else one fallback cover card, else none.
  cover_card_ids: string[];
}

// A resolved `[[Card Name]]` reference in a deck's description or primer.
export interface CardRef {
  key: string; // ref_key, as lib/markdown/cardRefs.ts cardRefKey makes it
  card_id: string; // scryfall_id: the hover image is /api/cards/{card_id}/image?v=normal
  name: string; // canonical card name
  set_code?: string;
  collector_number?: string;
}

export interface DecklistDetail extends Engagement {
  decklist: Decklist;
  color_string: string;
  cards: DecklistCard[];
  // The configured combos this deck's main board assembles. Always present,
  // possibly empty.
  combos: Combo[];
  user?: PublicUser;
  collections: Collection[];
  // Names the save could not match to a card. Present on the create/update
  // responses; absent on plain reads.
  unresolved?: string[];
  // The owner's featured picks in pick order, for the edit form. Empty when none.
  featured_cards: { card_id: string; name: string }[];
  // One entry per resolved `[[Card Name]]` reference in the description or primer.
  // Always present on detail, create and update responses; [] when none resolved.
  card_refs: CardRef[];
  // ref_keys the save could not resolve, in first-seen order. Present on the
  // create/update responses when non-empty; absent on plain reads.
  unresolved_refs?: string[];
  // 0–3 Scryfall ids for the share preview's art, as on DecklistListItem. A backend
  // that predates them omits the field, so readers treat it as `?? []`.
  cover_card_ids: string[];
}

// An Explore cube tile: the cube, its public active deck count, and its owner.
export interface ExploreCube extends CubeView {
  deck_count: number;
  owner?: PublicUser;
}
export type ExploreSort = "popular" | "recent";

export interface RunMeta {
  id: string;
  cube_id: string;
  trigger: string;
  status: string;
  decks_included: number;
  games_included: number;
  started_at: string;
  finished_at?: string;
}
export interface MetaSnapshot {
  total_decks: number;
  total_games: number;
  overall_winrate: number | null;
  avg_cmc: number | null;
  avg_color_count: number | null;
  mono_share: number | null;
  multi_share: number | null;
  // Share of decks running any of the Power Nine, and how many decks have played a
  // game and lost none. Null / 0 on a snapshot computed before these were added.
  power9_share: number | null;
  undefeated_decks: number;
}
export interface Overview {
  run: RunMeta;
  meta: MetaSnapshot;
}
export interface ColorStat {
  facet: string;
  facet_key: number;
  deck_count: number;
  games: number;
  wins: number;
  losses: number;
  winrate: number | null;
}
// One color's standing on one day of the color trend.
export interface ColorTrendColor {
  color: number; // a single WUBRG bit
  deck_count: number;
  // 0..1 of that day's color pie — normalized across the five colors, not against
  // total_decks, since a two-color deck plays two of them. Null on a day whose decks
  // are all colorless, where there is no pie to take a slice of.
  share: number | null;
}
// One day of the color trend, with every color present in WUBRG order — including the
// ones at zero, so the bands of a stacked area have a point at every x.
export interface ColorTrendPoint {
  as_of: string; // "2026-07-24" — a calendar day, never a timestamp
  total_decks: number;
  colors: ColorTrendColor[];
}

export interface CardStat {
  card_id: string;
  name: string;
  slug: string;
  image_normal?: string;
  image_art_crop?: string;
  color_identity: number;
  deck_count: number;
  inclusion_rate: number;
  games: number;
  wins: number;
  winrate: number | null;
}
export interface CardPair {
  card_b_id: string;
  name: string;
  slug: string;
  color_identity: number;
  co_count: number;
  pair_winrate: number | null;
}

// --- card detail (/cards/<slug>) ---

export interface Card {
  card_id: string;
  name: string;
  slug: string;
  mana_cost?: string;
  cmc?: number;
  type_line?: string;
  oracle_text?: string;
  color_identity: number;
  rarity?: string;
  image_normal?: string;
  image_art_crop?: string;
}
export interface DeckBrief {
  id: string;
  name: string;
  color_identity: number;
  splash_colors: number;
  quantity: number;
  games_played: number;
  wins: number;
  losses: number;
  winrate: number | null;
  owner?: string;
}
export interface CardDetail {
  card: Card;
  cube_id: string;
  in_pool: boolean;
  // null when the card is in no analyzed deck, or the cube has no analytics run yet.
  stat: CardStat | null;
  rank_by_inclusion: number | null;
  total_ranked: number;
  color_split: ColorStat[];
  color_count_split: ColorStat[];
  pairs: CardPair[];
  decks: DeckBrief[];
}

export interface InferColorsResult {
  color_identity: number;
  color_string: string;
  splash_colors: number;
  splash_string: string;
  resolved: string[] | null;
  unresolved: string[] | null;
}

// Combos the list assembles as typed — the same match the saved deck reports.
export interface InferCombosResult {
  combos: Combo[];
}

// inferColors exposes nothing stored, so any signed-in caller may use it; a cube_id
// the caller can read resolves against that cube's pool first.
export const inferColors = (req: { decklist_raw: string; cube_id?: string }) =>
  apiPost<InferColorsResult>("/decklists/infer-colors", req);

// inferCombos takes the cube read rule: a cube the caller can't read is a 404.
export const inferCombos = (req: { cube_id: string; decklist_raw: string }) =>
  apiPost<InferCombosResult>("/decklists/infer-combos", req);

// --- profiles, inbox, visibility (parent contract §C5) ---

export interface SocialLink {
  label: string;
  url: string;
}
export type CubeRole = "owner" | "admin" | "member";
// A cube as a user's cube list and profile pins carry it: the cube, the user's role
// in it, and how many decks are filed under it.
export interface UserCube {
  cube: Cube;
  role: CubeRole;
  deck_count: number;
  cover_card_ids: string[];
}
export interface Profile {
  user: PublicUser;
  profile: {
    pronouns: string | null;
    location: string | null;
    social_links: SocialLink[];
  };
  // In pin order.
  pinned_decks: DecklistListItem[];
  pinned_cubes: UserCube[];
  // True when the viewer is the profile's owner — the page shows its edit controls.
  is_self: boolean;
}
export type NotificationKind =
  | "pin_removed"
  | "deck_made_private"
  | "system"
  | "cube_admin_granted"
  | "cube_ownership_received";
export interface Notification {
  id: string;
  kind: NotificationKind;
  title: string;
  body?: string | null;
  // App-relative, e.g. /decks/<id>.
  link?: string | null;
  payload: Record<string, unknown>;
  read_at: string | null;
  created_at: string;
}
// A row of GET /cubes/{id}/members. cube_role may be absent from a backend that
// predates cube admins; lib/cubeRole.ts derives it from the cube's owner_id then.
export type CubeMember = PublicUser & { cube_role?: CubeRole };
export interface CubeMemberRole {
  user_id: string;
  role: "admin" | "member";
}
export interface CubeTransfer {
  new_owner_id: string;
  // The cube's name, typed by the owner; the backend compares it trimmed and
  // case-sensitively.
  confirm_name: string;
}
export interface UnreadCounts {
  invites: number;
  notifications: number;
}
export interface CubeVisibilityResult {
  cube: Cube;
  impact: VisibilityImpact;
}

export type DeckSort = "created" | "updated" | "played";
export interface DecklistQuery {
  cube?: string;
  user?: string;
  limit?: number;
  // "created" (the default) is newest upload first, "updated" newest edit first, and
  // "played" newest play date first with undated decks last.
  sort?: DeckSort;
}
// The body of POST /decklists. `cube_id` is the deprecated alias for a single
// collection; new callers send `collection_ids`.
export interface DecklistCreate {
  name: string;
  decklist_raw: string;
  archetype?: Archetype;
  // "YYYY-MM-DD". Omitted or "" stores no date; on an update, "" clears it and
  // omitted keeps it.
  played_at?: string;
  user_id?: string;
  wins?: number;
  losses?: number;
  // Blank clears the field (stored as null). Omitted on an update keeps it.
  description?: string;
  primer?: string;
  source_url?: string;
  event_name?: string;
  status?: string;
  cube_id?: string;
  collection_ids?: string[];
  is_public?: boolean;
  format?: string;
  // 0–3 main-board card names, in pick order. Omitted keeps the current picks; []
  // clears them.
  featured_card_names?: string[];
}
// PATCH /decklists/{id}: any subset. `collection_ids` replaces the deck's cube tags
// wholesale; its other tags are kept.
export type DecklistUpdate = Partial<Omit<DecklistCreate, "cube_id" | "is_public">>;
export interface CubeCreate {
  name: string;
  description?: string;
  card_list?: string;
  moxfield_public_id?: string;
  is_public?: boolean;
}
// PATCH /cubes/{id}: any subset. `featured_card_ids` is owner-only, 0–3 active pool
// cards in pick order; [] clears them.
export interface CubeUpdate {
  name?: string;
  moxfield_url?: string;
  description?: string;
  card_list?: string;
  featured_card_ids?: string[];
}
export interface ProfileUpdate {
  display_name?: string;
  bio?: string;
  // A preset key from lib/avatars, or "" for the default.
  avatar?: string;
  pronouns?: string;
  location?: string;
  social_links?: SocialLink[];
}
export interface PinsUpdate {
  // Ordered, full replacement: at most 15 decks and 3 cubes.
  deck_ids: string[];
  cube_ids: string[];
}
export interface AdminUserCreate {
  username: string;
  display_name: string;
  email?: string;
  password: string;
  role: string;
}

function query(params: Record<string, string | number | undefined>): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "") q.set(k, String(v));
  }
  const str = q.toString();
  return str ? `?${str}` : "";
}
const seg = encodeURIComponent;

// A card's art crop through the backend's image cache. The tile art uses it; crops
// are already the front face of a double-faced card.
export const cardArtUrl = (id: string) => `/api/cards/${seg(id)}/image?v=art_crop`;

// Reads go through apiGetOptional with no caching: privacy makes every one of these
// per-viewer, and a null — not a throw — is what a page renders as "unavailable",
// which is also how a route that is still a 501 stub has to look.

export const listDecklists = (q: DecklistQuery) =>
  apiGetOptional<DecklistListItem[]>(`/decklists${query({ ...q })}`, 0);
export const getDecklist = (id: string) =>
  apiGetOptional<DecklistDetail>(`/decklists/${seg(id)}`, 0);
// The deck as a signed-out visitor sees it: null for a private or missing deck. For
// share metadata and preview images only — never the page render, which is per viewer.
export const getPublicDecklist = (id: string) =>
  apiGetPublic<DecklistDetail>(`/decklists/${seg(id)}`);
export const createDecklist = (body: DecklistCreate) =>
  apiPost<DecklistDetail>("/decklists", body);
export const updateDecklist = (id: string, body: DecklistUpdate) =>
  apiPatch<DecklistDetail>(`/decklists/${seg(id)}`, body);
export const setDecklistVisibility = (id: string, isPublic: boolean) =>
  apiPut<DecklistDetail>(`/decklists/${seg(id)}/visibility`, { is_public: isPublic });

export const createCube = (body: CubeCreate) => apiPost<CubeView>("/cubes", body);
// Going private with any impact needs confirm=true; without it the server answers a
// 409 confirm_required dry run carrying the impact to show the owner.
export const setCubeVisibility = (id: string, isPublic: boolean, confirm = false) =>
  apiPut<CubeVisibilityResult>(`/cubes/${seg(id)}/visibility`, {
    is_public: isPublic,
    confirm,
  });

// Owner (or site admin) promotes and demotes; a cube admin may only set their own
// role to "member" (stepping down). Idempotent.
export const setCubeMemberRole = (
  cubeId: string,
  userId: string,
  role: "admin" | "member",
) =>
  apiPut<CubeMemberRole>(`/cubes/${seg(cubeId)}/members/${seg(userId)}/role`, { role });
// Owner-only, immediate. The new owner must already be an admin of the cube.
export const transferCube = (cubeId: string, body: CubeTransfer) =>
  apiPost<CubeView>(`/cubes/${seg(cubeId)}/transfer`, body);

// --- engagement: views, stars, explore ---

// A view is a side effect of opening the page, never something the page waits on or
// reports, so it resolves either way.
async function recordView(path: string): Promise<void> {
  try {
    await apiPost<void>(path);
  } catch {
    // ignored: a lost view is not worth surfacing
  }
}

// Resolves whether the server accepted the change, so an optimistic toggle can roll
// back on false (an owner's own deck is a 403, a deck gone private a 404).
async function setStar(path: string, starred: boolean): Promise<boolean> {
  try {
    await (starred ? apiPut<void>(path) : apiDelete<void>(path));
    return true;
  } catch {
    return false;
  }
}

export const recordDeckView = (id: string) => recordView(`/decklists/${seg(id)}/view`);
export const setDeckStar = (id: string, starred: boolean) =>
  setStar(`/decklists/${seg(id)}/star`, starred);
export const recordCubeView = (id: string) => recordView(`/cubes/${seg(id)}/view`);
export const setCubeStar = (id: string, starred: boolean) =>
  setStar(`/cubes/${seg(id)}/star`, starred);
// Public objects only, `limit` 1–50 (server default 12). Null on any failure, which
// the explore page renders as an empty list.
export const exploreDecks = (sort: ExploreSort, limit?: number) =>
  apiGetOptional<DecklistListItem[]>(`/explore/decks${query({ sort, limit })}`, 0);
export const exploreCubes = (sort: ExploreSort, limit?: number) =>
  apiGetOptional<ExploreCube[]>(`/explore/cubes${query({ sort, limit })}`, 0);

export const listNotifications = (limit?: number) =>
  apiGetOptional<Notification[]>(`/me/notifications${query({ limit })}`, 0);
export const markNotificationRead = (id: string) =>
  apiPost<void>(`/me/notifications/${seg(id)}/read`);
export const markAllNotificationsRead = () => apiPost<void>("/me/notifications/read-all");
export const getInboxUnread = () => apiGetOptional<UnreadCounts>("/me/inbox/unread", 0);

export const getProfile = (username: string) =>
  apiGetOptional<Profile>(`/profiles/${seg(username)}`, 0);
export const updateProfile = (body: ProfileUpdate) => apiPut<Profile>("/me/profile", body);
export const updatePins = (body: PinsUpdate) => apiPut<Profile>("/me/pins", body);
export const listUserCubes = (username: string, limit?: number) =>
  apiGetOptional<UserCube[]>(`/users/${seg(username)}/cubes${query({ limit })}`, 0);

export const createUser = (body: AdminUserCreate) => apiPost<PublicUser>("/admin/users", body);

// --- announcements ---

// Viewer groups and page types, each in the enum order the server normalizes to.
export type AnnouncementAudience = "logged_out" | "users" | "admins";
export type AnnouncementLocation =
  | "login"
  | "home"
  | "dashboard"
  | "deck_pages"
  | "cube_pages"
  | "own_profile"
  | "all_profiles"
  | "inbox"
  | "settings";

export interface Announcement {
  id: string;
  markdown: string;
  color: string; // "#rrggbb", lower-case
  audiences: AnnouncementAudience[]; // non-empty, de-duplicated, enum order
  locations: AnnouncementLocation[]; // likewise
  enabled: boolean;
  position: number;
  revision: number;
  created_at: string;
  updated_at: string;
}

// What the public endpoint exposes: just enough to render and to key a dismissal.
export type VisibleAnnouncement = Pick<
  Announcement,
  "id" | "markdown" | "color" | "revision"
>;

// Resolves to [] on any failure, never throws: banners are decoration, and the root
// page has to render unchanged when the endpoint is down. `locations` are every page
// type the current page counts as; the server returns each matching banner once.
export async function listVisibleAnnouncements(
  locations: AnnouncementLocation[],
): Promise<VisibleAnnouncement[]> {
  if (locations.length === 0) return [];
  try {
    // Enum values need no escaping, and a literal comma is what the server splits on.
    const list = await apiGetNoStore<VisibleAnnouncement[]>(
      `/announcements?locations=${locations.join(",")}`,
    );
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
}

// --- admin announcements ---

export interface AnnouncementCreate {
  markdown: string;
  color: string;
  audiences: AnnouncementAudience[];
  locations: AnnouncementLocation[];
  enabled?: boolean;
}
export type AnnouncementUpdate = Partial<AnnouncementCreate>;

export const listAdminAnnouncements = () =>
  apiGetNoStore<Announcement[]>("/admin/announcements");
export const createAnnouncement = (body: AnnouncementCreate) =>
  apiPost<Announcement>("/admin/announcements", body);
export const updateAnnouncement = (id: string, patch: AnnouncementUpdate) =>
  apiPatch<Announcement>(`/admin/announcements/${seg(id)}`, patch);
// ids must name every announcement exactly once; the response is the new order.
export const reorderAnnouncements = (ids: string[]) =>
  apiPut<Announcement[]>("/admin/announcements/order", { ids });
export const deleteAnnouncement = (id: string) =>
  apiDelete<void>(`/admin/announcements/${seg(id)}`);
