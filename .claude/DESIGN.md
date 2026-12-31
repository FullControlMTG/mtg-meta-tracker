# Design and architecture

This file absorbed the former `docs/DESIGN.md`, which has been removed.

## System shape

```
                    ┌───────────────────────────────────────────┐
                    │            Next.js (App Router)            │
  browser  ◀──────▶ │  /, /<username>[/decks|/cubes]   dynamic   │
                    │  /decks/[id], /inbox             dynamic   │
                    │  /cube/[id], /cube/[id]/cards    ISR       │
                    │  /decks/new         live color inference   │
                    └──────────────┬──────────────┬─────────────┘
                     rewrites /api │              │ POST /api/revalidate
                                   ▼              ▲ (on-demand render)
                    ┌──────────────────────────────┴────────────┐
                    │             Go backend (chi)               │
                    │  httpapi ─ appctx (Caller) ─ auth          │
                    │  store (pgx) ── PostgreSQL                 │
                    │  scryfall client   ingest (pasted lists)   │
                    │  jobs worker ── analytics engine           │
                    └──────────────┬────────────────────────────┘
                                   ▼
                             Scryfall API
```

Next.js owns rendering and UX; Go owns data, auth, external integrations, and
analytics. They speak JSON over `/api`, proxied by a Next.js rewrite so the
session cookie stays same-site and there is no CORS layer.

## Components

| Component | Responsibility |
|---|---|
| Next.js frontend | All rendering and UX. Proxies `/api/*` to the backend via a rewrite. |
| Go API (`httpapi`) | Routes, request auth, JSON. `server.go` is the route source of truth. |
| `store` | All SQL, hand-written, over pgx. Owns `migrations/`. |
| `ingest` | Cube pool sync: parse pasted list, resolve, diff `cube_cards`. |
| `decklist` | Decklist parsing and per-card resolution against the pool. |
| `scryfall` | Batched card client (75 identifiers per request), rate-limited. |
| `images` | Downloads and serves card images from a local cache. |
| `analytics` | Pure `aggregate()` over deck rows plus a persistence/promotion engine. |
| `jobs` | Postgres-backed queue, a polling worker, and a periodic scheduler. |
| `dbrestore` | Admin restore API's runner: lists dumps, runs one `store.RestoreDump` in the background with the worker paused. |
| `revalidate` | Calls the frontend's revalidation webhook after a recompute. |

## Data flow

```
admin pastes cube list
        │
        ▼
  cubes.card_list ──hash──▶ unchanged? stop
        │ changed
        ▼
  scryfall.Resolve (batched)  ──unresolved──▶ cube_sync_progress.unresolved
        │
        ▼
  cube_cards (soft-delete absent rows)  ──▶ enqueue recompute_analytics
                                                    │
player uploads deck                                 │
        │                                           │
        ▼                                           │
  decklist.ParseList → resolve vs pool → infer colors│
        │                                           │
        ▼                                           ▼
  decklists + decklist_cards ──enqueue──▶ jobs worker (2s poll)
                                                    │
                                                    ▼
                                    store.RecomputeDeckColors (whole cube)
                                                    │
                                                    ▼
                                    analytics.aggregate (pure)
                                                    │
                                                    ▼
                              analytics_runs + color_stats, color_trend_stats,
                              card_stats, card_pair_stats, meta_snapshot,
                              deck_metric_stats  → promote to is_current
                                                    │
                                                    ▼
                              POST /api/revalidate (shared secret) → revalidatePath
```

## The request Caller

Every backend operation receives a `context.Context` carrying a `Caller`, built by
auth middleware from the session cookie, or absent for public calls.

```go
type CallerKind int
const ( Public CallerKind = iota; Authenticated )

type Role int
const ( RoleUser Role = iota; RoleAdmin )

type Caller struct {
    Kind   CallerKind
    UserID uuid.UUID   // zero when Public
    Role   Role
}
```

Authorization lives in small predicates the handlers consult, e.g.
`caller.CanMutateOwned(deck.UserID)` = `Role == Admin || deck.UserID == caller.UserID`.
Reads of cubes, decks and profiles accept `Public` and apply the
[visibility model](#visibility-model); create/update/delete require `Authenticated`
plus an ownership, membership or role check. One auditable place per rule.

## Data model

Color identity is a 5-bit bitset (`SMALLINT`, 0–31): `W=1, U=2, B=4, R=8, G=16`;
colorless = 0.

| Table | Purpose | Key columns |
|---|---|---|
| `users` | accounts; `username` is never one of `domain.ReservedUsernames` | `id, username, email, display_name, bio, avatar (`0012`, preset key, NULL = default), role, password_hash (nullable)`; `0013` dropped the retired custom-URL column |
| `user_profiles` | profile fields not on `users` | `user_id (pk), pronouns (≤40), location (≤80), social_links jsonb array of {label, url}` |
| `profile_pinned_decks` | a user's pinned decks, ordered | `user_id, decklist_id, position 0–14`, `UNIQUE (user_id, position)` deferred |
| `profile_pinned_cubes` | a user's pinned cubes, ordered | `user_id, cube_id, position 0–2`, `UNIQUE (user_id, position)` deferred |
| `notifications` | the inbox's system messages | `id, user_id, kind (pin_removed\|deck_made_private\|system\|cube_admin_granted\|cube_ownership_received), title, body, link, payload, read_at, created_at` |
| `oauth_accounts` | Google links (table only — OAuth is unimplemented) | `user_id, provider, provider_account_id` |
| `sessions` | server-side sessions, revocable | `id (token), user_id, expires_at` |
| `cubes` | a card pool = one pasted list; selects its decks by tag | `id, name, owner_id (fk users, SET NULL), card_list (raw paste, source of truth), deck_tag (generated `cube:<id>`, unique), content_hash, moxfield_public_id (display only), last_synced_at, is_public, featured_card_ids (`0010`, ≤3), updated_at (trigger-maintained)` |
| `cube_members` | who may see a cube (the read boundary), and who administers it | `cube_id, user_id, joined_at, role (member\|admin, `0016`, default member)`, PK `(cube_id, user_id)`; owner is always a member, and their row's role is never read (`owner_id` decides) |
| `cube_invites` | pending/answered cube-join invites | `id, cube_id, invitee_id, invited_by, status (pending\|accepted\|declined), UNIQUE (cube_id, invitee_id)` |
| `cards` | Scryfall cache | `scryfall_id (pk), oracle_id, name, slug (generated), cmc, type_line, colors, color_identity, rarity, image_*, raw jsonb` |
| `cube_cards` | pool membership + history | `cube_id, card_id, quantity, added_at, removed_at (nullable), is_active, position (`0010`)` |
| `cube_sync_progress` | live progress for the admin sync UI | `cube_id (pk), status, cards_total, images_total/done/failed, unresolved text[]` |
| `decklists` | deck + metadata + record; the base unit, owned by no cube | see below |
| `decklist_card_refs` | resolved `[[Card Name]]` references in a deck's description and primer (`0015`) | `decklist_id (fk, CASCADE), ref_key (normalised name), card_id (fk cards)`, PK `(decklist_id, ref_key)` |
| `decklist_cards` | normalized deck contents | `decklist_id, card_id, card_name, quantity, is_resolved, board, position (`0010`)` |
| `combos` | an admin-named set of cards, per cube | `id, cube_id, name, description`, `UNIQUE (cube_id, name)` |
| `combo_cards` | the pieces of one combo | `combo_id, card_id, position` |
| `decklist_views` | unique signed-in views of a deck (`0008`) | `decklist_id, user_id, first_viewed_at`, PK `(decklist_id, user_id)`; both FKs `ON DELETE CASCADE` |
| `decklist_stars` | a user's star on a deck (`0008`) | `decklist_id, user_id, created_at`, PK `(decklist_id, user_id)`; both FKs `ON DELETE CASCADE` |
| `cube_views` | unique signed-in views of a cube (`0009`) | `cube_id, user_id, first_viewed_at`, PK `(cube_id, user_id)`; both FKs `ON DELETE CASCADE` |
| `cube_stars` | a user's star on a cube (`0009`) | `cube_id, user_id, created_at`, PK `(cube_id, user_id)`; both FKs `ON DELETE CASCADE` |
| `announcements` | admin-managed banners, targeted by viewer group and page (`0006`, `0007`) | `id, markdown (1–2000 chars after trimming spaces), color (#rrggbb, lower-case), audiences text[] (logged_out\|users\|admins), locations text[] (login\|home\|dashboard\|deck_pages\|cube_pages\|own_profile\|all_profiles\|inbox\|settings), enabled (default false), position (dense 0..n-1), revision, created_at, updated_at` |

`cards.slug` is a **generated** `STORED` column powering `/cards/<slug>`, so it
cannot drift from the name. It is not unique — two printings of a name are two
rows — so slug lookups tie-break rather than assume one hit.

`announcements.position` is the display order. The store keeps it dense on every
write: create appends at `max + 1`, reorder rewrites every row as 0..n-1, delete
renumbers what's left; those writes take a table lock so concurrent ones can't
leave a gap or a tie. `revision` keys browser dismissals: an edit that changes
`markdown`, `color`, `audiences` or `locations` bumps it, re-showing the banner to
everyone who closed it, while toggling `enabled` or reordering leaves it alone.
`audiences` and `locations` each hold at least one value (CHECKs) and are stored
de-duplicated in enum order (the order listed above), so that comparison is an exact
array compare and re-sending a set in another order is not an edit. `0007` replaced
the single `audience` column: each old value became its groups, and every row got
`{home,dashboard}`, the two views of `/` banners used to show on.

Views and stars live in their own tables rather than as counters on `decklists`:
updating a `decklists` row fires the `0003` triggers, and a view must never move the
deck's or its cubes' `updated_at`. The owner's own visits are never recorded and the
owner can't star their own deck. Rows outlive a deck going private (it just stops
being reachable) and go with the deck on delete. `store.DeckEngagement` counts a
whole listing in one query; every deck list item and the deck detail carry
`view_count`, `star_count` and `starred` (false signed out).

Cubes get the same in `cube_views`/`cube_stars` (`0009`) with the same rules, owner
being `cubes.owner_id`: updating a `cubes` row fires `cubes_touch_updated_at`, so a
view never touches it. An orphaned cube (null owner) excludes nobody.
`store.CubeEngagement` batches a listing the same way, and every `cubeView`
(`GET /cubes`, `GET /cubes/{id}`, create and patch responses) carries the three keys.

Explore (`store/explore.go`) lists public active decks and public cubes only, the same
for every caller (a member or admin never sees a private object there; only `starred`
differs). Popular is `star_count DESC, view_count DESC, created_at DESC`, Recent is
`created_at DESC`, both ending on `id` so ties are stable; the counts are joined as
aggregates so ordering and `LIMIT` run in SQL. Decks come back as `deckListItems`;
each cube is a `cubeView` plus `deck_count` (public active decks filed under it) and
`owner` (left off an orphaned cube).

`cube_sync_progress.unresolved` holds names Scryfall could not resolve on the last
sync. They are dropped from the pool, so surfacing them is what keeps a typo from
silently shrinking the cube.

### `decklists`

Metadata, the list, and the record all live in one table; the record is nullable
and added after the fact. A deck stands alone: it is filed under cubes (and, later,
other collections) by its tags, not by a foreign key — see
[Decks are the unit; cubes select them by tag](#decks-are-the-unit-cubes-select-them-by-tag).

```
id, user_id                     -- uploader; owner + admins get update/delete
format            text not null -- default 'limited' (0011); one of domain.Formats, checked by the API only
tags              text[]        -- collections it is filed under, e.g. cubes.deck_tag; GIN-indexed
is_public         boolean       -- default true; rows from before 0003 are false
featured_card_ids uuid[]        -- 0–3 cards whose art covers the deck's tile (0010)
name, description               -- description: ≤256 code points, checked by the API only
primer            text null     -- markdown, 1–5000 chars (CHECK, 0015); read by the deck detail only
color_identity    smallint      -- inferred bitset (splashes excluded)
splash_colors     smallint      -- inferred bitset of sub-threshold colors
archetype         text null     -- CHECK enum: aggro|control|midrange|tempo|combo
source_url        text null
decklist_raw      text          -- the raw pasted list
card_count        int
status            text          -- draft | active | archived
played_at         date null     -- the day it was played; set only for limited or collection decks (0017)
-- record (nullable, added later; updating these triggers a recompute)
games_played, wins, losses      -- int, default 0
event_name        text null
record_updated_at timestamptz null
winrate           numeric GENERATED ALWAYS AS
                    (CASE WHEN games_played>0 THEN wins::numeric/games_played END) STORED
created_at, updated_at
```

Deck create and `PATCH` take `featured_card_names` (0–3 unique names, matched
case-insensitively against the saved list's resolved main-board cards, as written
or canonical); omitting it keeps the picks, `[]` clears them, and a list edit
silently drops picks it removed (`httpapi/featured_cards.go`). The deck detail
returns them as `featured_cards: {card_id, name}[]`. Every deck list item, and the
deck detail (`decklistView`, so the create and `PATCH` responses too), carries
`cover_card_ids`: the picks, else the first resolved main-board card by
`position` that isn't a basic land (`type_line ILIKE 'Basic%'`), else `[]` —
`store.DeckCovers` answers a whole listing in one query (`store/covers.go`).

`decklist_cards` is the backbone of card-level analytics — one row per card, with
`card_id` resolved against the cube pool (`is_resolved = false` when a name cannot
be matched, so import problems are visible without losing data).

`decklist_cards.position` and `cube_cards.position` (`0010`) keep the pasted list's
order, 0-based, for the tiles' fallback cover art. A deck save numbers its rows by
`decklist.ParseList` entry order (all boards); a cube sync numbers the pool's
distinct printings by `card_list` order, and a soft-removed row keeps its last one.
Rows written before `0010` were numbered at boot by `store.BackfillCardPositions`,
which re-parses the stored list text (SQL can't) and only ever fills `NULL`s, so it
is a no-op once done; a row the list doesn't explain stays `NULL` and sorts last.
The cube content hash is order-independent, so a cube list that is only reordered
keeps its old positions until its content next changes.

A cube's `PATCH` takes `featured_card_ids` (owner only, 0–3 unique ids, each an
active pool card, else 400 `featured cards must be in the cube's pool`); omitting it
keeps the picks and `[]` clears them. `store.SetCubeFeaturedCards` checks the pool
and writes in one statement, and `SyncCubeCards` drops picks that left the pool, in
the sync's transaction. `cubeView` (so `/cubes`, `/cubes/{id}`, `/explore/cubes`)
and `UserCube` (`/users/{u}/cubes`, profile `pinned_cubes`) carry `cover_card_ids`:
the picks, else the first active non-basic pool card by `position`, else `[]`, from
one `store.CubeCovers` query per listing.

## Analytics schema

Every stat table is keyed by `run_id`. `analytics_runs(id, cube_id, trigger,
status, decks_included, games_included, is_current, started_at, finished_at)`
tracks executions; `is_current` marks the latest good run per cube, and pages read
`WHERE is_current`. A unique partial index enforces at most one current run per
cube.

### `color_stats` — four facets in one table

```
color_stats(run_id, facet, facet_key, deck_count, games, wins, losses, winrate)
```

- `exact_identity` → `facet_key` = the 0–31 bitset (WUBRG combos).
- `single_color` → `facet_key` = one color bit (decks *containing* W…).
- `color_count` → `facet_key` = 0–5 (mono / two-color / …).
- `splash_color` → `facet_key` = one color bit (decks *splashing* W…).

Answers "do blue decks win more?", "is two-color better than five-color?", and
per-combo winrates. `splash_color` is the **only** place splashes are counted;
they are excluded from the other three, so a GW deck with two red cards does not
read as a three-color deck.

### `color_trend_stats` — the color pie over time

```
color_trend_stats(run_id, as_of, color, deck_count, total_decks, share)
```

The one time series, and the only consumer of `decklists.played_at`. One row per
(day a deck was played, color); a deck with no `played_at` is dated by
`created_at::date` instead (`COALESCE` in `store.LoadDecksForAnalytics`). All five
colors are present on every day, including those at zero, so an area band has a
point at every x.

Cumulative: a row counts every deck dated on or before `as_of`, making the series
a meta trend rather than a per-night sample of whoever happened to build that
evening. `share` is normalized across the five colors, **not** against
`total_decks` — a two-color deck plays two colors, so the counts sum past the deck
total and would never stack to 100%. `total_decks` rides along so a reader can be
told "6 of 11 decks" rather than only a percentage. Splashes are excluded.

Days nobody played are absent rather than repeated: nothing changed, and the
straight line the chart draws between two points says that better than a row per
empty day would.

### `card_stats`

```
card_stats(run_id, card_id, deck_count, inclusion_rate, games, wins, losses, winrate)
```

Popularity is `inclusion_rate` (`deck_count / total_decks`), which is the table's
sort order. Performance is `winrate`, read alongside `deck_count` and `games`.

Note what `winrate` is *not*: a card's games are its **deck's** games, attributed
wholesale — every card in a deck inherits that deck's full record. This is the
attribution behind the removed statistics.

### `card_pair_stats`

```
card_pair_stats(run_id, card_a_id, card_b_id, co_count, pair_winrate)
```

Powers "most often played with" on a card page. Stored only for pairs with
`co_count >= 2` to bound the n² blow-up, both directions per pair, ranked by
`co_count` descending. Because the ranking is raw co-occurrence, the list skews
toward cube staples — it answers "what usually shares a deck with this card", not
"what is *specifically* associated with it".

### `meta_snapshot` and `deck_metric_stats`

```
meta_snapshot(run_id, total_decks, total_games, overall_winrate,
              avg_cmc, avg_color_count, mono_share, multi_share,
              power9_share, undefeated_decks, …)

deck_metric_stats(run_id, metric, bucket, deck_count, winrate)
```

Headline meta numbers, plus winrate by bucket (e.g. `metric='avg_cmc'`) so the
dashboard can chart "does a lower curve win?".

`power9_share` is the fraction of decks running at least one of the Power Nine,
matched by card name against a hard-coded list in `analytics.powerNine` — the
nine cards are the definition, so there is nothing on a card to derive it from.
`undefeated_decks` counts decks with at least one game played and no losses; a
deck with no record has not gone undefeated, it has not played.

Basic lands are excluded from `card_stats` and `card_pair_stats` — every deck
plays them, so they would top inclusion and co-occur with everything — and all
lands are excluded from mana-value averages.

## Jobs pipeline

```
write (deck create/update, record update, cube sync)
      │ enqueue job (coalesced by dedup_key)
      ▼
jobs worker ──▶ analytics recompute ──▶ new run promoted to is_current
      │
      └──▶ POST /api/revalidate {secret, paths[]} ──▶ revalidatePath
```

- `jobs(id, type, payload jsonb, status, scheduled_at, attempts, last_error,
  dedup_key)`. A worker goroutine polls every 2s and coalesces on `dedup_key`, so
  a burst of edits produces one recompute.
- Three job types are registered in `cmd/server/main.go`: `sync_cube`,
  `recompute_analytics` and `prune` (retention, below).
- **Retries.** A handler error re-queues the job (`pending`, `scheduled_at`
  pushed back 1m, then 2m) until it has run `jobs.MaxAttempts` (3) times; then it
  stays `failed` with `last_error`. A job whose type has no handler fails at once.
  If a newer pending job holds the same `dedup_key`, the failed one is not
  re-queued — the newer one covers it, and the unique pending index forbids two.
- **Recovery.** At boot, before the worker starts, `store.RecoverJobs` returns
  rows a restart left `running` to `pending`. One already at the attempt cap, or
  superseded by a pending job with its key, is marked `failed` instead, so a job
  that kills the process cannot crash-loop it.
- `internal/jobs/scheduler.go` re-enqueues `sync_cube` for every cube with a
  `card_list`, plus one `prune` job, every `SYNC_INTERVAL_MINUTES` (default 360),
  starting 30s after boot. Because the syncer content-hashes the list, a periodic sync on an
  unchanged cube is nearly free — its real job is to self-heal cubes whose last
  resolve failed.
- The image-download phase runs detached from the job and reports into
  `cube_sync_progress`, so that row — not the job's status — is what "finished"
  means to the admin UI.

## API surface

`backend/internal/httpapi/server.go` is the source of truth. Every route sits in one
of four tiers, and `routes_test.go` pins each one to its tier. Public (no session,
nothing per-object to gate):

```
GET  /api/health          GET /api/cards/{id}/image   (self-hosted cache)
GET  /api/cards/sample    GET /api/today              (server date, in APP_TIMEZONE)
POST /api/auth/login      POST /api/auth/logout        GET /api/auth/me
```

Optional auth — no session required; each handler applies the
[visibility model](#visibility-model) to the object it exposes and 404s anyone who
can't read it (`httpapi/access.go`: `requireCubeAccess`, `requireDeckAccess`;
`readableDecks` filters lists). Nothing here writes:

```
GET  /api/cubes/{id}           (+ viewer_role: owner|admin|member; absent for anonymous and non-members)
GET  /api/cubes/{id}/cards     GET /api/cubes/{id}/combos
GET  /api/cubes/{id}/members   (anyone who can read the cube; each user carries cube_role)
GET  /api/cards/{slug}[?cube=] (the card is public; ?cube= adds that cube's readable decks)
GET  /api/decklists?cube=&user=&sort=created|updated|played&limit=1-200   (one of cube/user required; default created; played puts undated decks last)
GET  /api/decklists/{id}
GET  /api/analytics/overview|colors|color-trend|cards|pairs   (?cube= required)
GET  /api/profiles/{username}  GET /api/users/{username}/cubes?limit=
GET  /api/explore/decks|cubes?sort=popular|recent&limit=1-50   (public objects only, default 12; no object check)
GET  /api/announcements?locations=a,b   (enabled banners for the caller's group on any of those pages, each once: {id, markdown, color, revision})
```

Authenticated — every write, and reads of the caller's own things. Cube
administration is gated inside the handlers per the
[permission table](#the-cube-is-the-write-boundary) (`requireCubeAdmin`,
`requireCubeOwner`); filing a deck under a cube needs the deck owner's membership
(`requireCubeMember`). "admin-level" below is owner, cube admin or site admin;
"owner-level" is owner or site admin:

```
GET    /api/users                  GET /api/users/{username}
PATCH  /api/users/{id}             POST /api/users/{id}/password
PUT    /api/me/profile             PUT /api/me/pins
GET    /api/cubes                  (only the caller's cubes; admin sees all)
POST   /api/cubes                  (any user; creator becomes owner + member)
PATCH  /api/cubes/{id}             PUT /api/cubes/{id}/visibility                   (admin-level)
DELETE /api/cubes/{id}                                                              (owner-level)
POST   /api/cubes/{id}/sync        GET /api/cubes/{id}/sync-status                  (admin-level)
POST   /api/cubes/{id}/combos      PATCH /api/combos/{id}   DELETE /api/combos/{id} (admin-level)
DELETE /api/cubes/{id}/members/{userId}       (admin-level; an admin target needs owner-level)
PUT    /api/cubes/{id}/members/{userId}/role  {"role":"admin"|"member"} (owner-level, or an admin stepping down)
POST   /api/cubes/{id}/transfer   {"new_owner_id","confirm_name"} -> cube view     (owner-level)
GET    /api/cubes/{id}/invites     POST /api/cubes/{id}/invites                     (admin-level)
POST   /api/cubes/{id}/view        (cube read rule; idempotent; owner -> 204, nothing recorded)
PUT    /api/cubes/{id}/star        DELETE /api/cubes/{id}/star   (cube read rule; idempotent; owner PUT -> 403)
GET    /api/me/invites             POST /api/invites/{id}/accept|decline           (invitee)
GET    /api/me/notifications       POST /api/me/notifications/{id}/read|read-all
GET    /api/me/inbox/unread        ({invites, notifications} counts for the menu badge)
POST   /api/decklists              PATCH /api/decklists/{id}   PUT /api/decklists/{id}/visibility
PATCH  /api/decklists/{id}/record  DELETE /api/decklists/{id}
POST   /api/decklists/infer-colors (no object check; optional cube_id only steers printings)
POST   /api/decklists/infer-combos (cube read rule)
POST   /api/decklists/{id}/view    (deck read rule; idempotent; owner -> 204, nothing recorded)
PUT    /api/decklists/{id}/star    DELETE /api/decklists/{id}/star   (deck read rule; idempotent; owner PUT -> 403)
```

A deck's `format` is one of `domain.Formats` (`domain/formats.go`, mirrored by hand
in `frontend/lib/formats.ts`). `POST /api/decklists` defaults it to `limited`; both
it and `PATCH /api/decklists/{id}` trim and lower-case a sent `format` and answer
`400 {"error": "format must be one of: standard, …, other"}` for anything off the
list. A PATCH without `format` leaves the stored value alone, even an off-list one
from before the list existed. There is no DB `CHECK` against the list.

A deck's `description` (plain text with inline markdown) and `primer` (block
markdown) are optional strings on `POST /api/decklists` and
`PATCH /api/decklists/{id}`. Both are trimmed, and a blank value is stored as `NULL`
and left out of JSON. Length is counted in code points of the trimmed raw source
(markdown syntax counts), against `domain.DeckDescriptionMaxLen` (256) and
`domain.DeckPrimerMaxLen` (5000) in `domain/decklist_text.go`, mirrored in
`frontend/lib/deckText.ts`. Anything longer is rejected with
`400 {"error": "description must be at most 256 characters"}` or
`400 {"error": "primer must be at most 5000 characters"}`, and nothing is saved. On
PATCH, an omitted field is left unchanged (even a description stored over today's
limit), and `""` clears it. Only the primer has a DB `CHECK`. `primer` comes back on
`GET /api/decklists/{id}` and on create and PATCH responses only. Every listing
reads `store.decklistCols`, which leaves it out.

Both fields may hold `[[Card Name]]` card references. `decklist.ParseCardRefs`
(`decklist/cardrefs.go`) finds them, skipping code spans and fenced or indented code,
and reduces each to its `ref_key` (`decklist.CardRefKey`: trimmed, lower-cased, inner
whitespace collapsed; mirrored by `cardRefKey` in `frontend/lib/markdown/cardRefs.ts`).
The name between the brackets is 1–150 code points with no `[`, `]` or newline, and
only the first `decklist.MaxCardRefs` (100) distinct keys per deck are resolved. A
create, or a PATCH that sends `description` or `primer`, re-parses both stored fields
and resolves the keys with `Resolver.ResolveCardRefs` (the deck's first cube's pool,
then Scryfall), then replaces the deck's `decklist_card_refs` rows in the deck write's
transaction; a PATCH that sends neither leaves them alone. A name that matches nothing
gets no row and never fails the save, and neither does Scryfall being down: every key
is then reported unresolved. The detail, create and PATCH responses carry
`card_refs: [{key, card_id, name, set_code?, collector_number?}]`, always present and
possibly `[]`, read joined to `cards`; create and PATCH also carry
`unresolved_refs: [ref_key…]` in first-seen order, omitted when empty.

`DeckForm` edits both on create and edit, each with a `CharCount` counter that turns
red, and disables Save, over its limit. The primer has a Write/Preview toggle; Preview
renders `Markdown` `block` without `cardRefs`, so references look unresolved until
saved. The edit page sends either field only when it changed, since setting one
re-resolves the deck's card references. A save whose response carries
`unresolved_refs` stays on the form and lists them, with a link to the deck (on create
the submit button goes away, so a second click can't make a second deck).

The deck page renders the description with `Markdown` `inline` and the deck's
`card_refs`. A non-empty primer gets a Primer button (`DeckPrimer`) that opens it with
`Markdown` `block` in a `Modal` with `variant="sheet"`: a wide panel as tall as the
viewport, with a scrolling body, over a blurred deck page (`backdrop-filter`, falling
back to the plain dim). `#primer` is a deep link. Loading it opens the overlay, and
opening or closing rewrites the hash with `history.replaceState`, so it adds no history
entry.

Admin only (site administration; `requireAdmin` answers a signed-out caller 401, as
`requireAuth` does, and a signed-in non-admin 403): `DELETE /api/users/{id}`,
`POST /api/admin/users`, `POST /api/admin/analytics/recompute`, the
`/api/admin/db/*` restore routes, and the announcement banners:

```
GET    /api/admin/announcements         (all, disabled included, by position)
POST   /api/admin/announcements         {markdown, color, audiences, locations, enabled?} -> 201 (enabled defaults false)
PATCH  /api/admin/announcements/{id}    any subset of those fields
PUT    /api/admin/announcements/order   {ids} -> the new order; ids must be an exact permutation
DELETE /api/admin/announcements/{id}    -> 204
```

`httpapi/announcements.go` validates (`422 invalid_field` on `markdown`, `color`,
`audiences`, `locations` or `ids`), trims markdown, lower-cases the color and
normalizes both arrays before storing; a malformed or unknown `{id}` is 404. An
empty or unknown `audiences`/`locations` value is 422, as is a missing, empty or
unknown `?locations=` on the public read. `groupFor` maps the caller to their one
group: `logged_out` with no session, otherwise `users` or `admins` by role (an
admin is not in `users`). A page that is several locations asks for all of them
(`/cube/x/decks/y` is `cube_pages,deck_pages`).

**A read checks exactly what it exposes (I5).** Stored cube data — pool, combos,
members, decks — needs the cube read rule; a deck needs the deck rule; computing over
the caller's own input (a pasted list sent to `infer-colors`) needs no object check.
`route_objects_test.go` pins each read route to the object it checks. That is why
colors and combos are two endpoints: `infer-combos` returns stored cube data and
`infer-colors` does not.

Errors are `{"error": "<message>"}`. The filing, visibility, profile and pin rules
answer with a structured error that adds `code` and `details`
(`httpapi/coded_errors.go`): `privacy_conflict` and `confirm_required` (409),
`not_in_pool`, `pin_limit`, `pin_invalid` and `invalid_field` (422), and
`not_member` (403). The frontend's `ApiError` carries all three fields.

After a profile, pin or visibility change the backend revalidates `/<username>` of
every affected user.

Google OAuth is **not implemented**: only the `oauth_accounts` table exists. The
`GOOGLE_*` config and Jenkins credentials were removed until a route needs them.

## Frontend pages

Decks and profiles are first-party, top-level pages; everything cube-specific lives
under `/cube/[id]/…`. The cube's tab bar (Overview / Cards / Decks / Manage) is on
the cube *layout* (`app/cube/[id]/layout.tsx`), not the global nav. The layout fetches
the cube, which 404s anyone who can't read it — that fetch is the access gate. The
layout's header also holds the cube's `ObjectEngagement` (view count and
`StarButton`, counts only for the owner). It records one `recordCubeView` per cube
visit for a signed-in non-owner. Because the layout stays mounted across tab
switches, changing tabs doesn't record another view.

The header shows the site icon and an Explore link (for everyone, bold on
`/explore`). Everything about the signed-in user is in the
user dropdown (`UserMenu`): Create deck, Create collection, then Profile, My decks,
My cubes, Inbox (with an unread badge from `/me/inbox/unread`), Settings, Admin
(admins only), Sign out.

The bar is `--nav-h` (44px) tall. On `/explore`, and on `/` signed out, `Nav` adds
`nav--overlay`: a translucent, borderless bar whose negative bottom margin lets the
page run under it, so a page there leaves `--nav-h` of top room if its content would
be covered (announcement banners are pushed down for it). At ≤640px the bar is sticky
and `useHideOnScroll` slides it away on scroll down past its own height and back on
scroll up; an open account menu keeps it in place. It clamps `scrollY` to the
page's real scroll range, so an iOS overscroll bounce on a page that fits the screen
(the landing, `/login`) never hides it.

`Footer`, from the root layout, ends every page. On `/` signed out and on `/login`, the
marquee pages, it's `site-footer--overlay`: the © line alone on a fixed, blurred strip
along the bottom edge, so those pages still fit one screen without scrolling. Everywhere
else it's the full `site-footer`: the © line and links to FullControlMTG, Explore and
the GitHub repo, in normal flow, never fixed. The `body` is a flex column at least
`100svh` tall and the footer's `margin-top: auto` takes the slack, so on a short page it
sits on the bottom edge and on a long one at the end of the scroll. `body > *` gets
`width: 100%`, because a flex item with `margin: 0 auto` (`.container`) would otherwise
shrink to its content. On `/` it renders nothing until the session resolves, like
`Home`.

Deck and cube tiles are `DeckTile` and `CubeTile`, the only tile markup: Explore and
profile pins both use them: Explore in an `AutoGrid min="13.75rem"`, profile pins
still in the older `.tile-grid` (one column at ≤640px either way). Their meta line
never widens a tile: a long archetype truncates (`ItemTile.module.css`). A tile with
`cover_card_ids` gets `.item-tile--art` (text in `--on-marquee` over the art); an
empty list keeps the plain surface tile. Tile art is two shared components; tiles
and forms reuse them rather than fork them.
`CardArtBackground` takes a listing's `cover_card_ids` and fills its
`position: relative` parent with 0–3 art crops (`cardArtUrl`): one fills the tile,
two or three are split by "/" seams 20° off vertical (clip-path polygons in container
units, faded with a mask across each seam), under a dark scrim in both schemes, so
text on it uses `--on-marquee`. An image that fails drops out and the rest re-split.
`FeatureCardPicker` is the ordered 0–3 pick list (type-ahead combobox, move, remove)
for the deck form's and cube manage page's featured cards. It renders as a `Field`,
and its `hint` and `error` props fill that Field's slots. The deck form offers the
textarea's main-board names as typed (`lib/decklistNames.ts` mirrors
`decklist/parse.go`'s section and quantity rules), drops picks a list edit removes,
sends `featured_card_names` on edit only when the picks changed, and shows the
server's featured-card 400 in the field's `error`. The cube manage page's settings form offers
the active pool (`GET /cubes/{id}/cards`), not the textarea, since an edited list only
reaches the pool on its sync. It pre-fills from `cube.featured_card_ids`, sends
`featured_card_ids` in the same `PATCH` only when the picks changed, reloads the pool
and the picks after a sync finishes, and shows the featured-card 400 on the field.

- `/` — signed-in **dashboard**: a link to the caller's profile, their latest 10 decks
  and latest 5 cubes by last update, and the pending-invite banner. An empty list
  shows muted text with a link to create one (`/decks/new`, `/collections/new`).
  Signed out: the landing, one screen over the card marquee: title, tagline, and an
  "Explore →" link to `/explore` (Sign in is in the header). *(client)*
- `/explore` — public, signed in or out: **Decks** and **Cubes**, each a **Popular**
  and a **Recent** grid of 12 tiles from `/api/explore/*` (four reads in parallel).
  Deck tiles (`DeckTile`) show name, `ColorPips`, owner, archetype and
  `EngagementStats`; cube tiles (`CubeTile`) show name, owner, public deck
  count, card count and `EngagementStats`. Skeleton tiles while loading; an empty or
  failed read shows "No public decks/cubes yet." Sits under the overlay nav, so it
  pads `--nav-h` at the top. *(client)*
- `/[username]` — the public profile, readable signed out: header (avatar, bio,
  pronouns, location, social links), pinned decks and cubes as `DeckTile`/`CubeTile`
  grids (decks without the owner line; cubes with the profile owner's `RoleBadge`
  and deck count). With `?cube=` it adds the
  player's stats and decks **within that cube** (radars, the 31-combination wheel, a
  deck list). The owner edits it in place (`ProfileEditor`, `PinPicker`). Dynamic, not
  ISR: the response is per-viewer. `/users/:username[/*]` 301s here, query string
  kept; the names a user can't take because of this live in
  `domain.ReservedUsernames`.
- `/[username]/decks`, `/[username]/cubes` — everything of that user's the viewer can
  read. Decks show `CollectionChips` ("Standalone" when filed under no cube); cubes
  show `RoleBadge` and `PrivacyBadge`.
- `/decks/[deckId]` — the deck page, in four regions top to bottom: a `PageHeader`
  (name; meta line of colour pips, privacy badge, owner, date, card count, format
  label and archetype; collection chips), one wrapping action bar (`ObjectEngagement`,
  Primer, the owner's Edit/record links and privacy switch `DeckPrivacyToggle`), About
  (description, then stat tiles) and Body (card fan, combos, unresolved note, source).
  `ObjectEngagement` is the view count and `StarButton` (counts only for the owner), plus one
  `recordDeckView` per page load for a signed-in non-owner. *(dynamic: fetched per
  viewer, no cache)* `/cube/[id]/decks/[deckId]`
  redirects here, and `/decks` redirects to the caller's `/<username>/decks` (or
  `/login`).
- `/decks/new[?collection=<cube id>]`, `/decks/[deckId]/edit` — the deck form: list
  with live color inference, an "Add to a collection" checkbox revealing the collection
  picker (`CollectionPicker`: a select of the caller's cubes not yet chosen, the chosen
  ones as removable chips in order; unchecking clears the choice), a Public checkbox,
  on create a "Track record" checkbox (offered once a cube is chosen) revealing W–L,
  and inline rendering of the 409/422 filing errors (`ConflictNotice`). The
  cube-scoped new/edit routes redirect here.
- `/collections/new[?type=<key>]` — the create-collection form (`CollectionForm`): a
  Type select fed by `COLLECTION_TYPES` in `lib/collections.ts` (Cube only; an unknown
  `type` falls back to it) with the type's one-line description under it, name, a
  Public checkbox, then Members when the type takes invites (`InviteePicker`: a user
  search, the staged invitees as removable chips). Creating a cube sends the invites
  and lands on its Manage page. *(client)*
- `/cube/[id]` — the cube **overview** (color charts, the color trend, card table,
  headline `meta_snapshot` numbers). *(ISR 3600)*
- `/cube/[id]/cards` + `/cube/[id]/cards/[slug]` — the pool (card-fan engine), and per-
  card detail (inclusion, most-played-with, decks playing it). *(ISR 300)* The pool and
  a deck's cards share `CardBrowser`, which groups (color / mana value / type / board /
  none; `groupCardsBy`) and then sorts within each group (color / mana value / name /
  type, either direction; `sortCardsBy`), both in `lib/colors.ts`, both client-side and
  neither in the URL. The pages pass the cards ungrouped, so the API response is the same
  whatever the reader picks — the seam a later card-level cache sits behind. The pool
  opens grouped by color, a deck by board; only a deck offers the board grouping.
- `/cube/[id]/decks` — the cube's filterable deck table (`?q=/?sort=/?dir=`).
  *(dynamic)*
- `/cube/[id]/manage` — for whoever can manage the cube (owner, cube admin, site
  admin): cube settings + pool sync, visibility (with the confirm-impact modal,
  `CubeVisibilityPanel`), members + invites with each member's `RoleBadge`, combos.
  Owner-level users (the owner or a site admin) also get Make admin / Remove admin on
  member rows, transfer ownership (a two-step modal: pick an admin, then type the cube
  name, `TransferOwnershipSection`) and the Danger zone; a cube admin may only remove
  plain members and step themselves down. Who sees which control is
  `lib/cubeRole.ts`, which falls back to `owner_id` when the backend omits
  `viewer_role`/`cube_role`; the backend still enforces every rule. *(client)*
- `/inbox` — the caller's pending cube invites (accept/decline), then system messages
  (newest first, mark read / mark all read). `/invites` redirects here. *(client)*
- `/login`, `/settings` (avatar picker, change password), `/admin` (an index of admin pages), with
  `/admin/users/manage` and `/admin/users/add` (site admin: roles, delete, create
  users, reset passwords).

## Frontend layout

Every page is built from a few layout primitives with a fixed spacing scale, so
siblings never collide: space between things belongs to the parent that holds them.

**Rules.**

1. **A parent owns spacing.** A component never sets its own outer `margin`; the gap
   between siblings comes from the parent's `Stack`, `Cluster` or `AutoGrid`.
2. **No inline layout styles.** `style={{…}}` is only for runtime data values: a
   colour from data, a computed position (hover previews), or a custom property
   (`style={{ "--pct": … }}`). `display`, `flex*`, `grid*`, `gap`, `margin*`,
   `padding*`, `width`/`height`, `font-size` and `text-align` go in CSS.
3. **Where CSS lives.** Primitives and new component or page styles go in a co-located
   CSS Module (`Foo.module.css` beside `Foo.tsx` or `page.tsx`). `globals.css` keeps
   only tokens, element base rules and the existing shared classes; add no new global
   classes.
4. **Mobile-first.** Base styles are the phone layout. The one breakpoint is 640px,
   written `@media (min-width: 641px)` for the wider screen. The phone extras of the
   shared classes (sticky nav, 32px hit areas, chip truncation) sit in the
   "phone first" section near the end of `globals.css`, undone by its one 641px block.
   The single `max-width: 640px` rule is `.hide-mobile`: it hides elements whose own
   display differs (a `th`, a chip, a row's aside), so a min-width rule couldn't
   restore each one.
5. **`min-width: 0`** on every flex or grid child that holds text or inputs, or wide
   content (a date input on iOS, a table, a long name) pushes into its neighbour. The
   primitives do this for their children.
6. **Tap targets** for buttons, action-row links and form controls are at least
   44×44px under `@media (pointer: coarse)`.

**Tokens** (`:root` in `globals.css`): `--space-xs` 0.25rem, `--space-sm` 0.5rem,
`--space-md` 1rem, `--space-lg` 1.5rem, `--space-xl` 2.5rem. A primitive's `gap` prop
(`"xs"`…`"xl"`) maps one-to-one onto them.

**Primitives** (`components/layout/`, imported from `@/components/layout`; server
components, each with its own `.module.css`). `Stack`, `Cluster` and `AutoGrid` take
`as` (the element, default `div`) and `className`.

- `Stack({ gap = "md" })` — vertical flow; children get `margin-block: 0`.
- `Cluster({ gap = "sm", justify = "start", align = "center" })` — a row that always
  wraps; `justify` is `start | between | end`, `align` is `center | baseline | start`.
- `AutoGrid({ min = "16rem", gap = "md" })` — equal columns,
  `repeat(auto-fit, minmax(min(<min>, 100%), 1fr))`; one column below `min`.
- `PageHeader({ title, meta, actions, children })` — a `header`: the `h1` (wraps
  anywhere), then a `Cluster` of `meta`, then `children` (chips), then a `Cluster` of
  `actions`. An omitted slot renders nothing.
- `Field({ label, htmlFor, hint, error, children })` — label (`htmlFor` the control's
  id), control, hint, then `error` with `role="alert"` in `--bad`; gap `xs`.
- `FieldRow({ children })` — short `Field`s side by side, stacked on a phone
  (`AutoGrid` with `min="11rem"`, gap `md`).

**Base control fixes** (`globals.css`). Inputs, selects and textareas get
`min-width: 0; max-width: 100%`. On iOS (`@supports (-webkit-touch-callout: none)`)
date and time inputs drop their native appearance, which otherwise sizes them to
their content and spills them out of a narrow column; the tap still opens the native
picker.

**Modal** (`components/Modal.tsx`, styles in `Modal.module.css`). The default dialog
is a panel of at most `min(520px, 100vw − 2 × --space-md)`, bottom-aligned on a phone
and centred above 640px. `variant="sheet"` (a deck primer) is full-screen on a phone
and an 820px-wide, viewport-tall panel above 640px, over a blurred page. In both the
body is what scrolls, so the header and its close button stay put.

**Definition of done** for a layout change, at 360, 390, 768 and 1280px wide in light
and dark mode, on every page it touches:

- no element overlaps another;
- no horizontal page scroll (`document.documentElement.scrollWidth <=
  window.innerWidth`), except inside an explicitly scrollable table wrapper;
- a long name (60+ characters, no spaces) wraps rather than overflowing;
- `grep 'style={{'` finds only data-value styles;
- 1280px looks the same or better, with no feature or behaviour change;
- `npx tsc --noEmit` and `npm run build` pass, and the PR has 360px and 1280px
  screenshots of each page (or says the step was skipped).

## Key decisions

### Visibility model

Cubes and decks each carry `is_public`. New ones default to public; everything that
existed before migration `0003` landed private, so the deploy that introduced the flag
exposed nothing. Public means anyone, signed out included. The read rules
(`store/access.go`, applied by `httpapi/access.go`):

| Object | Who can read |
|---|---|
| Cube | `is_public`, **or** caller is admin, **or** caller is a member |
| Deck | `is_public`, **or** admin, **or** owner, **or** a member of any cube whose tag the deck carries |
| Profile | everyone, signed out included |
| Pinned items | shown only if readable by the viewer — by I1/I2, always |

An unreadable object is a 404, never a 403, so existence stays hidden. Writes keep
their rules: owner or admin for a deck, cube owner or admin for cube administration.
Three invariants hold the model together:

- **I1:** a public deck never carries a private cube's tag. Otherwise a private
  cube's members-only decks would be on a page anyone can open.
- **I2:** a pinned deck is the pinner's own and public; a pinned cube is public and
  the pinner is a member of it.
- **I3:** removing a member from a cube deletes their pin of that cube
  (`store.RemoveCubeMember`). It never deletes or untags their decks — decks belong to
  the user, not the cube.

Cube aggregates are the one place the deck rule doesn't apply per deck (**I4**):
analytics, `decks_included`/`total_decks`, and the `deck_count` of a user's cubes
count every active or archived deck filed under the cube, private ones included, and
are as readable as the cube. They never name a deck. Anything that lists or links
individual decks filters them by the deck rule, so a signed-out viewer of a public
cube can see a total above the number of decks listed.

**Conflicts are refused, not resolved.** A deck change that would break I1 or I2 —
making a deck public while it sits in a private cube, filing a public deck into a
private cube, making a pinned deck private — is rejected with 409
`privacy_conflict` listing every blocking cube or pin (`store.SetDeckPublic`,
`httpapi/deck_filing.go`). The user fixes those first, so the change goes in cleanly.
`privateCollections` takes the cubes `FOR SHARE`, so a deck can't read a cube as
public while that cube is going private.

### A cube going private cascades

The one exception to refusing is a cube going private (`PUT /cubes/{id}/visibility`,
`store.SetCubePublic`). Without `confirm: true` and with anything at stake, it is a
dry run: 409 `confirm_required` with the impact — the decks that would go private,
the deck and cube pins that would go, the users who would be told — and nothing is
written. Confirmed, one transaction sets the cube private, sets every deck carrying its
tag private (I1), deletes pins of those decks and of the cube (I2), and writes **one
notification per affected user**: `pin_removed` if any of their pins went, else
`deck_made_private`. Going public changes only the cube; its decks stay as they are.

### The cube is the write boundary

`cube_members` is who may file decks under a cube and read it while it is private
(owner included). Who administers it is the caller's **effective role**
(`store.CubeRole`): `owner` when they are `cubes.owner_id`, else their member row's
`role` (`admin` or `member`), else none. Site admins bypass every check. A member who
lacks the role gets 403 (`"only the cube owner or an admin may do that"` for
admin-level actions, `"only the cube owner may do that"` for owner-only ones); a
non-member gets 404. Gating is per-handler via `requireCubeAccess` /
`requireCubeAdmin` / `requireCubeOwner` / `requireCubeMember` (`httpapi/access.go`),
not middleware, because the cube id arrives variously in the path (`/cubes/{id}/…`)
or a `?cube=` query.

| Action | Allowed |
|---|---|
| Edit details / featured cards, pool sync, visibility, combos, list/send invites | owner, cube admin |
| Remove a plain member | owner, cube admin |
| Remove an admin | owner only |
| Remove the owner | nobody (409; transfer first) |
| Assign a deck to another member (`resolveOwner`) | owner or cube admin of one of the deck's cubes |
| Promote / demote (`PUT …/members/{userId}/role`) | owner, or a cube admin demoting themselves |
| Transfer ownership (`POST …/transfer`) | owner only |
| Delete cube | owner only |

Only an existing member can be an admin, and removing an admin drops the role with
the membership. The owner's role can't be set (409): ownership moves only by
transfer, to an existing admin (409 otherwise), with `confirm_name` matching the
cube name after trimming (400 otherwise; the UI asks for it too, since there is no
undo). `store.TransferCubeOwnership` locks the cube row and, in one transaction,
sets `owner_id`, drops the old owner (if any; a site admin may transfer an orphaned
cube) to admin, and writes the new owner's `cube_ownership_received` notification.
A real promotion to admin writes `cube_admin_granted`; demotion writes nothing.

`viewer_role` on `GET /cubes/{id}` (and the transfer response) is the caller's
effective role, so the frontend can gate Manage. Listings carry the profile or
dashboard user's `role` instead, which avoids one more query per cube.

Any signed-in user can create a cube (creator = owner + first member); owners and their
cube admins manage its list/sync/combos/members/visibility. The `admin` role is now only
site administration (users, manual recompute, restore). Invites are in-app (there is
no email and no public signup, so the invitee already has an account): an owner or cube admin
invites by username → `cube_invites` pending row → the invitee accepts in their inbox, which
enrolls them. Being public opens a cube's pages, not its membership.

Membership is opt-in: an invite is the only way in besides creating the cube.
No migration may enroll users. The original backfill seeded every user into any
cube with no members; because the schema then re-ran on every boot, a cube whose
sole owner was deleted was opened to all users on the next deploy, so that seed was
removed. The baseline's remaining backfill hands an orphaned cube's *ownership* to
the first admin, which grants no membership. It now runs once, so a cube orphaned
later keeps `owner_id` NULL; admins bypass the owner check anyway.

### Decks are the unit; cubes select them by tag

Decks used to belong to one cube through `decklists.cube_id` and were deleted with
it. Since migration `0002_decklist_centric` a deck is the base unit and a cube is a
**collection** that *selects* decks: each cube has a generated, unique
`deck_tag = 'cube:' || id`, and its decks are `d.tags @> ARRAY[c.deck_tag]`
(`store.deckInCube`, the one place that spells it). Everything else a cube has —
pool, members, invites, combos, analytics runs — is still keyed by `cube_id`.

- A deck is **standalone** by default. On create or edit the owner files it under
  any cubes they are a member of (`collection_ids`, a full replacement of the deck's
  `cube:` tags; other tags are kept). The deprecated `cube_id` in a request body is
  an alias for `collection_ids: [cube_id]`, and `cube_id` in a response is derived:
  the oldest cube whose tag the deck carries, absent if none. Deck responses carry
  `collections`, the cubes it is filed under that the caller can read, oldest first.
- Filing needs the **deck owner** to be a member of each cube (admins bypass), and
  the [pool subset check](#filing-a-deck-checks-it-against-the-pool).
- A list resolves against the first chosen cube's pool, then Scryfall; a standalone
  deck resolves against Scryfall alone.
- Deleting a cube doesn't delete its decks; they become standalone.
- `deck_tag` is generated so it cannot drift and needs no backfill, on migrate or
  restore. A collection that wants a richer filter than one tag should get its own
  column when it exists, not a reinterpretation of this one.

### Filing a deck checks it against the pool

A deck filed under a cube must be buildable from that cube (`store.CheckPoolSubset`).
The check runs when a deck joins a cube it wasn't in, and when the list of a deck
already in a cube changes:

- The mainboard and sideboard are checked; the maybeboard is exempt, and so are the
  basic lands (`Plains, Island, Swamp, Mountain, Forest, Wastes`, and Snow-Covered).
- Each card must match an **active** `cube_cards` row by `oracle_id`, any printing.
  Copies are summed across main and side and across printings, and must not exceed
  the pool row's `quantity`. An unresolved card fails.
- Cubes are checked in order. The first that fails answers 422 `not_in_pool` with
  every violating card (`missing`, `quantity` or `unresolved`), and nothing is saved.

Existing decks are grandfathered until their list or collections are edited, and a
cube re-sync never revalidates decks.

### Profiles and pins

A profile lives at `/<username>` and is public. `display_name`, `bio` and
`avatar` stay on `users`; `pronouns`, `location` and `social_links` live in
`user_profiles`. `PUT /me/profile` validates them (`httpapi/profiles.go`): a social
link takes any label but its URL must be https, on `archidekt.com`, `moxfield.com`,
`youtube.com`, `youtu.be`, `x.com`, `twitter.com`, `instagram.com` or `facebook.com`
(or a `www.`/`m.` subdomain), at most six links. Failures are 422 `invalid_field`
naming the field.

Avatars are presets, not uploads or URLs. `avatar` holds one of the 32
`domain.AvatarKeys` (`domain/avatars.go`; `frontend/lib/avatars.ts` mirrors it), or
NULL for the default avatar. Keys in display order, by picker group: Planeswalkers
`ral liliana nissa teferi ajani`; Legends `nezahal emrakul ulamog kozilek zhulodok
gitrog serra-angel solemn-simulacrum elesh-norn jin-gitaxias sheoldred urabrask
vorinclex admiral-brass`;
Kindred `merfolk zombie goblin elf cat dog robot`; Mana `mana-w mana-u mana-b mana-r
mana-g mana-c`. Retiring a key means a data migration to its successor: `0014`
moved `eldrazi` to `emrakul`. `PUT /me/profile {"avatar": key}` sets it, `""` clears
it, and any other value is 422 `invalid_field` `reason: "unknown_avatar"`. The
allowlist is enforced in Go only, with no DB CHECK, so a restore never rejects a user
row and a new avatar needs no migration. An unknown stored key renders as the
default. User payloads carry `avatar` only when set. Custom avatar URLs are gone:
`0012` cleared them and `0013` dropped the column, so `PUT /me/profile` answers a
URL field with 400 like any unknown field. Admins can't set
avatars: `PATCH /users/{id}` has no avatar field. The frontend renders every avatar through
`components/Avatar.tsx` (`avatarSrc` maps a missing or unknown key to
`/avatars/default.svg`): 72px in the profile header, 24px in the nav user menu,
20px on deck owner lines (deck page and `DeckTile`).
Users pick one on `/settings` (`components/AvatarPicker.tsx`): a click saves at
once with `PUT /me/profile {avatar}`, highlighting optimistically and reverting if the
save fails, then calls the session `refresh()` so the nav updates without a reload.

`PUT /me/pins` replaces the caller's pins in order: up to 15 of their own public
decks and 3 public cubes they're a member of (I2), else 422 `pin_limit` or
`pin_invalid`. Positions are rows with a deferred unique constraint, so a reorder
swaps slots inside one transaction.

Profiles at the top level mean a username could shadow a route. The names in
`domain.ReservedUsernames` can't be taken; `POST /admin/users` answers 422
`invalid_field` `reason: "reserved"`. Matching is case-insensitive, like login.
Migration `0003` renamed every existing holder of the original list to
`<name>-user` (or the next free `-user-N`). A new top-level route needs its segment
added to the Go list and a new migration that renames any holder the same way
(`0005` did this for `collections`), recorded in `laterReserved` in
`store/profiles_test.go`, which checks the lists agree.

An unknown URL 404s inside the app's own route tree at any depth. One segment lands
on `[username]`, which calls `notFound()`; two or more land on
`app/[username]/[...rest]/page.tsx`, which only calls `notFound()` and never fetches.
Both render the root `app/not-found.tsx` with Nav and Footer. Nothing may fall
through to Next's built-in `/_not-found`: `SessionProvider`'s mount-time
`router.refresh()` can't apply that page's tree, falls back to a full reload, and
loops. Static segments and the `/api` rewrite still win over the catch-all.

### Inbox and notifications

`/inbox` holds two things: pending cube invites (`cube_invites`) and system messages
(`notifications`). A notification has a `kind` (`pin_removed`, `deck_made_private`,
`system`, `cube_admin_granted`, `cube_ownership_received`), a title, an optional
body, an app-relative `link`, a `payload`, and `read_at`. The private-cube cascade,
promotion to cube admin and receiving a cube's ownership write them. The user dropdown's
badge is `GET /me/inbox/unread`, pending invites plus unread notifications, re-read on
every navigation.

### `cubes.updated_at` is trigger-maintained

"Latest cubes" sort by `cubes.updated_at`, which means *the last time anything a
member would notice changed*. Triggers in migration `0003` keep it, so no Go code has
to remember to:

- `BEFORE UPDATE ON cubes` stamps it when `name, description, card_list, is_public,
  last_synced_at, owner_id, moxfield_public_id` or `featured_card_ids` (`0010`)
  changes. `content_hash` alone
  doesn't count.
- `combos` and `combo_cards` inserts, updates and deletes bump the combo's cube;
  `cube_members` inserts and deletes bump the cube.
- `decklists` inserts and deletes bump every cube whose tag the deck carries, and an
  update does too **only when** `updated_at` or `tags` changed — before and after, so
  the cube a deck leaves moves as well as the one it joins.

That last condition is the contract with Go: every owner edit and record update sets
`decklists.updated_at`, while the analytics color recompute rewrites
`color_identity`/`splash_colors` alone and must keep not touching it, or every cube
would look freshly edited after each recompute. A bump skips a cube already bumped in
the same transaction (`updated_at < now()`), so a bulk statement rewrites each cube
once.

### Analytics are precomputed, not queried live

Any write that affects aggregates enqueues a `recompute_analytics` job keyed
`recompute:<cubeID>`, which dedupes concurrent triggers. The worker recomputes
every snapshot for the cube, writes a new `analytics_runs` row, and promotes it to
`is_current`; pages read the current run.

Trade-off: the whole cube is recomputed for a single deck edit. At this scale that
is cheap, and it makes every snapshot mutually consistent — no partially-updated
run is ever visible.

### Combos are matched on read, not stored per deck

A deck's colors are inferred once and written to its row; its combos are not.
`store.MatchCombos` runs the match every time a deck is read, against the cube's
current definitions — the same call `POST /api/decklists/infer-combos` makes for
the deck form's live preview while a list is being typed, so the form and the saved
page cannot disagree.

The reason is that combos are configured after the fact. An admin adds "Thoracle"
long after the decks that play it were uploaded, and a stored answer would leave
every one of them wrong until each was saved again — the problem
`RecomputeDeckColors` exists to clean up for colors. Reading is cheap enough to
make that unnecessary: a deck holds forty cards and a cube a handful of combos.

Pieces are matched on `oracle_id`, not `scryfall_id` (`store.comboKeyExpr`): a
combo names one printing and a deck resolves its own, so matching on the printing
would miss decks that genuinely run the combo. Only the mainboard counts, as with
colors and card stats — a piece in the sideboard is not a combo the deck can
assemble. Editing a definition revalidates the cube's deck pages
(`revalidateCubeDecks`).

### Rendering is chosen per page

Index and per-viewer pages (`/`, `/<username>`, `/<username>/decks`,
`/<username>/cubes`, `/decks/[deckId]`, `/cube/[id]/decks`) are dynamic. Cube pages
are ISR: `revalidate = 3600` for cube analytics, `300` for cards and cube pools.
After a recompute the backend calls the frontend's `/api/revalidate` with a shared
secret.

Rejected: making index pages static. They were prerendered during `next build`,
where the backend does not exist, so they shipped empty and served that for a full
revalidate window (fixed in `f9361fe`).

Consequence: with `REVALIDATE_URL` unset — the default in dev — the webhook is a
silent no-op and pages fall back to their ISR window. A page that looks stale in
dev is usually this, not a slow job.

### Link previews

Open Graph and Twitter-card tags come from Next's metadata API. The root layout sets
`metadataBase` (`SITE_URL` from `frontend/lib/site.ts`, defaulting to
`https://decks.fullcontrolmtg.com`) and the site-wide `openGraph`/`twitter` fields;
images come only from the `opengraph-image.tsx`/`twitter-image.tsx` file convention,
never `openGraph.images`. `app/opengraph-image.tsx` is the site default every page
inherits. A page that sets its own `openGraph` or `twitter` object replaces the
root's wholesale, so it repeats the site-wide fields. A cube's tags come from
`generateMetadata` in `app/cube/[id]/layout.tsx` and its image from the
`opengraph-image.tsx` beside it, so every tab under `/cube/<id>` shares one preview;
a tab page that sets its own `title` still overrides the layout's.

Images are drawn by `frontend/lib/og.tsx`: `renderShareImage` lays up to three
card art crops (`loadCardArt`, from the backend's public image proxy) side by side
with the tiles' soft 20° diagonal seams (`CardArtBackground`'s geometry in pixels:
Satori takes `clipPath` and a gradient `maskImage`, but drops a fragment's
children, so the panels are a plain array) and re-encodes the
PNG to a JPEG with `sharp`, because crawlers like WhatsApp drop images over ~300 KB.
Text uses `next/og`'s bundled default font (regular weight only), so no font file
is committed.

Share data is read with `apiGetPublic`, which never forwards cookies and never
redirects: a preview shows only what a signed-out crawler can see, and the result
is safe in the shared ISR cache. A private or missing item falls back to the site
default. `SITE_URL` is read at build time by static pages, so the Dockerfile and
compose pass it to the build as well as the runtime.

### Schema as versioned migrations

Schema changes are numbered files in `backend/internal/store/migrations/`
(`NNNN_description.sql`), embedded in the binary. At startup `store.Migrate` takes a
Postgres advisory lock, then applies each file not yet recorded in
`schema_migrations (version, name, applied_at)`, in version order, each in its own
transaction together with its `schema_migrations` row. A failing file rolls back,
nothing after it runs, and the server exits before it listens. On an empty database
`store.Migrate` builds the latest schema; it is the entry point for anything that
needs one. The restore path applies the same files inside its own transaction
([Flashing the database from a dump](#flashing-the-database-from-a-dump)).

`0001_baseline.sql` is the old `schema.sql`, frozen. Before migrations, that file
was re-applied on every boot, so every statement had to be idempotent and every
backfill re-ran forever. That is how a one-time membership seed went on to open
private cubes. Because the baseline is still idempotent, a database it built (prod
included) accepts it as `0001` with no data change.

Earlier models, both tried and dropped: a separate migration container (`efcd26a`
replaced it with a committed dump), and a `db/schema.sql` applied by Postgres on
first init (`dcdda9a` moved to re-applying `schema.sql` from the binary).

Rules:

- Never edit a file that has shipped. Change the schema in the next-numbered file.
  Version numbers must be unique; the loader rejects a misnamed or duplicate file
  rather than skipping it.
- A file runs once, so it may be non-idempotent: plain `ALTER TABLE … ADD COLUMN`,
  `DROP COLUMN`, one-shot backfills.
- It runs inside a transaction, so nothing that refuses one (`CREATE INDEX
  CONCURRENTLY`, `VACUUM`).
- It runs against prod data. Backfill before tightening to `NOT NULL` or adding a
  `CHECK`.
- Upgrading a database built by the pre-migration `schema.sql` is covered by
  `TestMigrateUpgradesPreMigrationDatabase` (its fixture is
  `store/testdata/schema_pre_migrations.sql`).

### Recompute rather than backfill

Deck colors are inferred at save time, so stored values can drift from the current
rule. `store.RecomputeDeckColors` re-derives every deck in a cube from the cached
`cards` rows (no Scryfall calls), and the analytics job runs it before
aggregating. A rule change therefore converges on the next run.

Consequence: changing a color rule needs no data migration. The rules live once,
in `domain.PrintedColors`; SQL only projects the raw Scryfall fields they read
(`store.printedColorsCol`), so ingest and recompute cannot disagree.

### Colors come from casting cost, not color identity

A deck's colors are the colors in the casting costs of its nonland cards (Scryfall
`colors`), never `color_identity`. Color identity counts mana a card *produces*,
which made a Selesnya deck running a Mox Sapphire come out blue (`3fe29c9`).

Scryfall omits top-level `colors` on multi-faced cards and reports them per face,
so cast colors union only faces that **have a mana cost**: both halves of a split
card, an adventure, and a modal DFC count; a transform card's back does not,
because it is turned up rather than cast.

Sorting asks a different question — what colors the card *is* — so a nonland
groups by the union of **every** face's colors (`PrintedColors.CardColors`).
Etali, Primal Conqueror (red front, green back) is cast for red, so a mono-red
deck stays mono-red, but it sorts as a red-green card, which is where a player
looks for it.

A color on under 10% of a deck's nonlands (`domain.SplashThreshold`) is a splash:
stored in `decklists.splash_colors`, excluded from `color_identity` and from every
color analytic except the `splash_color` facet.

### Cube pools are pasted lists, fingerprinted

Moxfield's API blocks the app (`c229182`), so `cubes.card_list` is the source of
truth. `content_hash` fingerprints the entry set — name, printing, and quantity —
so an unchanged list skips resolution entirely. `resolverVersion` is folded into
the hash and bumped whenever resolution changes what a given list produces,
invalidating every stored fingerprint on deploy.

Unresolvable names are recorded in `cube_sync_progress.unresolved` and shown on
the admin page rather than silently shrinking the pool (`7a21be0`, `10a2f83`).

### Self-hosted card images

Images are downloaded on miss and served from `/api/cards/{id}/image`
(`894883d`). Production uses a named Docker volume rather than a bind mount so
Docker seeds it from the image with the backend's UID already set — a bind mount
lands root-owned and unwritable (`226efd3`, and the earlier fixes `2f1770f`,
`be44537`).

### Dates are the server's, in the playgroup's timezone

`decklists.played_at` is an optional deck field, not part of the win/loss record;
the record PATCH deliberately does not touch it, so entering a record later cannot
re-date a deck. Create stores NULL when `played_at` is omitted or `""`; deck PATCH
clears it with `""` and leaves it alone when absent or null. The deck form shows
Date played, never required, only while the deck is in a collection or its format
is Limited, and sends `""` while it is hidden, so a standalone constructed deck
saves undated. Every deck is still dated by `created_at` and `updated_at`: `DeckTable`
has Played, Created and Updated columns (undated decks sink under Played either way),
`deckQuery` has `date:`/`created:`/`updated:`, and a missing play date matches no
`date` term at all.
"Today" means today in `config.Timezone` (`APP_TIMEZONE`, default
`America/Los_Angeles`), because the container runs in UTC where the day rolls over
mid-afternoon locally. `GET /api/today` exposes it so a
date picker opens on the playgroup's day. `time/tzdata` is compiled into the binary
because the deploy image has no `/usr/share/zoneinfo`.

Dates cross the wire as `"2006-01-02"` inbound and midnight-UTC RFC3339 outbound.
The frontend reads the calendar day off the string (`isoDay`/`fmtDate`) because
`new Date("…T00:00:00Z")` renders the previous day west of Greenwich.

### The deck list filters with a query language, client-side

`DeckTable` is the one deck-list element, and every page that shows decks uses it.
Its filter is a line of text in the `field:value` language of `lib/deckQuery.ts` —
`losses:0 games>0 c:ur` — parsed to a predicate over the list the page already
fetched. Terms are ANDed, `-` negates one, quotes group a value, and a bare word
searches the deck name. The grammar is deliberately GitHub's and Scryfall's rather
than one invented here, since the playgroup types Scryfall queries anyway.

The extensibility is the `FIELDS` table, not boolean algebra: a filterable field is
one entry, and it is then parseable, documentable (the panel's reference is
generated from it) and linkable for free. There is no OR and no parentheses.
`format:` (alias `f:`) matches both the stored value and its `lib/formats.ts`
label, so `format:modern` and `format=limited` read the way the deck page shows them.

Two consequences worth knowing:

- The filter runs in the browser over the whole list, so the backend keeps serving
  one cacheable payload per page and the filter is instant. This holds because a
  playgroup's deck count is in the hundreds. A cube with tens of thousands of decks
  would want this pushed into `store.DecklistFilter` instead.
- `GET /api/decklists` therefore denormalizes the owner (`user`) and the cube
  (`cube_name`) onto each item — `user:` and `cube:` have nothing to match against a
  bare uuid. Both are read whole and mapped in the handler rather than joined per
  deck.

Filtering is opened from a button in the table's toolbar, which hosts the page's own
heading and buttons so the control costs no vertical space. A query in the URL
(`?q=`, plus `?sort=`/`?dir=`) is applied on the server for first paint and opens the
panel, so a list that arrives filtered shows what filtered it; the live query is
mirrored back with `history.replaceState` rather than a router push, since re-running
the server component would refetch the same payload to render the same rows. This is
how a stat links to the rows behind it — the "Undefeated decks" tiles on the cube and
player pages link to the same decks they counted, best record first, from the shared
`UNDEFEATED_TERMS`.

### No chart library

Charts are hand-rolled SVG (`ColorWinrateChart`, `RadarChart`, `ColorTrendChart`,
`ColorWheelGrid`) or CSS grid. The MTG palette is semantic and cannot be re-picked
for contrast — white is a near-white and black a near-black — so every fill carries
a `--pip-ring` outline, and charts add a legend, direct labels, and a tooltip
naming every series so identity never rests on hue alone.

Charts size to their container's width, and their text has to stay readable at
360px. A small viewBox scaled up is fine (`RadarChart`'s 260 units), but a wide one
scaled down to a phone's card is not: `ColorTrendChart`'s 720 units drew its 10px
axis labels at 4px. So `ColorTrendChart` measures its container (a
`ResizeObserver`) and, below 720px, makes its viewBox exactly that wide, drawing 1:1;
from 720px up it scales as before.

Where a mark encodes a *count* rather than an identity it takes a single-hue
`--accent` ramp instead of the mana colors, stopping well short of solid so the
number printed over it keeps its contrast on both surfaces. `ColorWheelGrid` runs
both at once: the wheel glyph is identity (mana colors, or `--grid` for a
combination never built), and the cell behind it is magnitude (the `--accent`
ramp). The glyph carries its own `--surface` disc so it reads the same over any
tint.

### All 31 color combinations, not just the pairs

`ColorWheelGrid` replaced a 5×5 pairing heatmap, which had the wrong shape: a pair
is a Cartesian product, but a deck's colors are a *subset*, so every deck above two
colors dissolved into unrelated pair cells. The grid comes back via the pentagon —
rotating the color pie by a fifth maps each *kind* of combination onto itself, so
mono, allied pair, enemy pair, shard, wedge and four-color are each an orbit of
exactly five, plus WUBRG alone: 6 × 5 + 1 = 31, every combination once. Rows are
the anchoring color, columns are the family, and since the families run 1, 2, 2, 3,
3, 4 colors deep the column axis is also the color-count axis. A row is therefore
not "every deck containing white" — that question belongs to the Colors Played
radar. The component's header comment carries the full derivation.

`ColorTrendChart` stacks its bands by where each color stands on the most recent
point, largest on top, rather than in fixed WUBRG order — the last point is the
one a reader came for. Legend and tooltip follow the same order.

## Deployment

Jenkins deploys `main` to one host with `docker compose` (`Jenkinsfile`,
`docker-compose.yml`). Checkout, Preflight, Lint & Type-check, Integration Tests
and Prepare Environment run on every branch; everything after them is one `Deploy` stage
group behind `isMain()`. That helper accepts `BRANCH_NAME` (multibranch jobs) or
`GIT_BRANCH` (`origin/main`, plain pipeline jobs), because a bare
`when { branch 'main' }` reads only `BRANCH_NAME` and would skip every deploy in a
plain job.

Inside `Deploy`, in order:

1. **Build Images**: `docker compose build`, while the old deployment still
   serves. A broken build fails here and prod stays up.
2. **Backup Database**: a `pg_dump -Fc` of the running prod database (see below).
3. **Teardown**: `docker compose down --remove-orphans`, never `-v`.
4. **Start**: `docker compose up -d --no-build`, which uses the images from step 1.
5. **Health Check**, then **Smoke Test** (`/api/health`).

### Pre-deploy database dumps

The dump runs before Teardown because the new backend applies its schema when it
boots. That makes the dump the last copy of the data from before the change.

- **Where.** The `/pwspool/software/mtg-meta-tracker/dump/` bind mount, a sibling
  of `postgres/`. It is never inside `postgres/`, which is Postgres' own data
  directory.
- **Name.** `mtg_meta_<UTC yyyyMMdd'T'HHmmss'Z'>_<git short sha>.dump`, for
  example `mtg_meta_20261115T081737Z_f8a625a.dump`. Each name records when the
  dump was taken and which commit was about to deploy, and the names sort by time.
- **Format.** Postgres custom format (`-Fc`), so `pg_restore` reads it whatever
  version wrote it, and can restore a single table.
- **How.** `docker compose run --rm -T db-dump` starts an ephemeral
  `postgres:16-alpine` on `appnet` (the "tools" profile keeps `up` from starting
  it), so the Jenkins agent needs no `pg_dump`. The script is piped in on stdin.
  Writing, checking and pruning all happen inside that container, because the dump
  directory is on the Docker host and the agent may not be able to see it.
- **Safety.** The dump is written to a hidden `.partial` file and checked with
  `pg_restore --list`. Only then is it renamed into place, so a failed dump never
  looks like a good one. Any failure fails the build before Teardown, which leaves
  the old deployment running. If no `db` container is running (a first deploy),
  the stage logs that and skips the dump. Files are mode `0600`, since a dump
  holds password hashes and sessions.
- **Retention.** `DUMP_KEEP` in the `Jenkinsfile` (default 30). After each dump,
  every matching file beyond the newest `DUMP_KEEP` is deleted. Pruning sorts by
  file name rather than mtime, and files that don't match the pattern are left
  alone.

Restoring one is [Flashing the database from a dump](#flashing-the-database-from-a-dump).

### Flashing the database from a dump

`store.RestoreDump` replaces the database with the contents of any dump, whatever
schema version wrote it:

1. `pg_restore` the dump, unchanged, into a scratch database `restore_scratch_<ns>`
   on the same server (created from `template0`, dropped afterwards either way).
2. Upgrade the scratch copy in place: apply every migration it has not recorded
   (`store.upgradeSource`; a pre-migration dump takes the idempotent baseline
   first). This is what carries data a migration *moves* — `0002` turns
   `decklists.cube_id` into a cube tag — which a by-name column copy would drop.
   A migration that fails here is not fatal: the copy goes ahead from the last
   version that applied, and the report's `upgrade_error` says so.
3. In **one transaction** on the target: drop and recreate the current schema
   (`public` in prod), apply every migration, then copy each table from the
   scratch database in foreign-key order (`store.Reimport`).
4. Print or return a report: which migrations upgraded the dump, then per table, rows copied and skipped, columns dropped
   and columns blanked.

Copy rules: only columns in both the upgraded dump and the schema are copied. A column the
schema dropped is discarded; one it added gets its default or NULL; generated
columns (`cards.slug`, `decklists.winrate`) are recomputed; `schema_migrations`
is never copied. A renamed column is not detected: it reports as dropped plus
blanked, and its data is lost. Rows move as `COPY` text, so a widened column type
still copies. A table is tried in one `COPY`; if that fails it is retried row by
row under savepoints and the rejected rows (a new `CHECK`, `NOT NULL`, or a foreign
key to a row that was itself skipped) are skipped and listed, not fatal. Any other
error rolls the whole transaction back and the live data is untouched. Nothing
resets sequences, since no table has one; a future `serial` column would need it.

**Never on deploy.** A deploy applies pending migrations in place after the
pre-deploy dump. The drop-and-reimport cycle silently discards data in dropped or
renamed columns, so it runs only when an admin asks for it, from one of two
entry points:

- **CLI**, an ephemeral container that shares the backend image and migrations.
  Stop the live backend first, so it is not serving or running jobs mid-restore:

  ```sh
  docker compose stop backend
  docker compose run --rm backend restore --file /dumps/<file>.dump
  docker compose start backend
  ```

  The image's entrypoint is `/server`, so the subcommand is `restore`, not
  `/server restore`. Dumps written before the backend user could read them are
  root-owned `0600`; add `--user root` for those.
- **Admin API**, in the running backend. `GET /api/admin/db/dumps` lists the
  `*.dump` files in `DUMP_DIR` (default `/dumps`, the dump directory mounted
  read-only), newest first. `POST /api/admin/db/restore` with
  `{"dump": "<file>.dump", "confirm": "replace the database"}` starts the restore
  in the background and returns `202`. While it runs the worker is paused (after
  its job in flight finishes) and every route except `/api/health` answers `503`.
  Afterwards `GET /api/admin/db/restore` returns the state and the report. That
  status lives in memory, not the `jobs` table, which the restore replaces. The
  `sessions` table is restored too, so the admin may need to sign in again.

Both need `pg_restore` (the backend image installs `postgresql16-client`) and a
database role that may `CREATE DATABASE`. Jenkins chowns each new dump to the
backend's uid 10001 so the API can read it. Tests:
`TestReimportIntoLatestSchema` and `TestRestoreDumpFromPreMigrationSchema`, which
skips without `pg_dump` and `pg_restore` on PATH.

### Taking a dump by hand

The pre-deploy dump is automatic, but one can be taken any time — before a risky
restore, or to rehearse a migration elsewhere. On the prod host, from the checkout,
this does what Jenkins' Backup Database stage does (same directory, name pattern,
check and ownership, so retention and the restore API both pick it up):

```sh
docker compose run --rm -T \
  -e DUMP_FILE="mtg_meta_$(date -u +%Y%m%dT%H%M%SZ)_$(git rev-parse --short HEAD).dump" \
  db-dump <<'SH'
umask 077
tmp="/dump/.$DUMP_FILE.partial"
pg_dump -Fc -f "$tmp"
pg_restore --list "$tmp" >/dev/null
chown 10001:10001 "$tmp"
mv "$tmp" "/dump/$DUMP_FILE"
echo "wrote /dump/$DUMP_FILE"
SH
```

To rehearse a restore off prod, copy the file to a machine with the dev database up
and run `cd backend && go run ./cmd/server restore --file <path>.dump` (it uses the
dev `DATABASE_URL` default and needs `pg_restore` on PATH). The report's first line
lists the migrations the dump was upgraded through. Rolling *code* back past a
migration means restoring a dump taken before it with the *old* binary: a new
schema has no columns the old code reads.

## Dependencies

Backend: `go-chi/chi/v5`, `google/uuid`, `jackc/pgx/v5`, `golang.org/x/crypto`,
`golang.org/x/sync`. Nothing else direct.

Frontend: `next`, `react`, `react-dom`, `react-markdown` and `sharp` at runtime;
`typescript` and `@types/*` in dev. No UI, styling, charting, or data-fetching
library.

`sharp` (pinned, with its prebuilt `@img/*-linuxmusl-x64` binaries in the lockfile
for `node:20-alpine`) only re-encodes link-preview images from Satori's PNG to JPEG;
see [Link previews](#link-previews).

`react-markdown` (v9) renders all untrusted markdown, through one shared element,
`components/Markdown.tsx` (`<Markdown source profile cardRefs?>`). It was added rather
than hand-rolling a parser because the text is untrusted markup: it builds React
elements, never `innerHTML`, and with `skipHtml` and no `rehype-raw` plugin raw HTML is
skipped; its default URL sanitizer neutralises `javascript:` links and image sources.
Don't add `rehype-raw`, pass a custom `urlTransform`, or swap in an HTML-string
renderer. Profiles:

- `banner` — the admin-authored announcement banners (`AnnouncementBanner`): `img`
  is dropped to keep banners small and headings flatten to `.announcement-banner-heading`.
- `inline` — deck descriptions: an allowlist of `strong`, `em`, `code`, `a`, with
  `unwrapDisallowed` so paragraphs and every other block construct fall back to their
  text. No wrapper or block element, so it can sit inside a `<p>`.
- `block` — deck primers, in a `div.markdown`: adds paragraphs, lists, blockquote, code blocks,
  `hr`, `br` and headings, shifted down two levels (`#` → `h3`, clamped at `h6`).

In `inline` and `block`, links open in a new tab with `rel="noopener noreferrer
nofollow ugc"` and a link the sanitizer emptied renders as text (banner links are
unchanged). An image embeds only in `block` and only when `isAllowedImageUrl`
(`lib/markdown/images.ts`) passes: `https:` and an exact host in
`SCRYFALL_IMAGE_HOSTS` (`cards.scryfall.io`, `svgs.scryfall.io`). Any other image is
rewritten, before the sanitizer runs, into a link to its URL labelled with its alt
text (or the URL), or into that label alone inside a link.

Card references: in `inline` and `block` (not `banner`), `remarkCardRefs`
(`lib/markdown/cardRefs.ts`) turns `[[Card Name]]` in text nodes into an `<a
data-card-ref>` that `Markdown` renders as `CardRefLink`. The name between the brackets
is trimmed and must be 1–150 code points with no `[`, `]` or newline; anything else, and
anything in inline code, a code block or a link's text, stays literal. `cardRefKey`
(trim, collapse whitespace, lower-case) must match the backend's `ref_key`. A reference
with a matching `cardRefs` entry shows the canonical name, links to the printing on
Scryfall (`lib/scryfall.ts`, shared with `CardFan` and `ComboList`) or an exact-name
search, and on hover devices shows `/api/cards/{card_id}/image?v=normal` via the shared
`CardPreview` (also `CardStatsTable`'s). An unmatched one shows the name as written,
links to the search and has no hover.

Dismissals live in the browser
only: `localStorage` key `pws.announcement.dismissed.<id>` holds the dismissed
`revision`, so an admin edit re-shows the banner (`lib/announcements.ts`).

A page renders `<AnnouncementBanners locations={[…]} />` with every location value it
counts as, outside the page's `.container` as the first thing under the nav: the stack
is full-bleed, flush against the nav with square corners, and only its inner wrapper
keeps the 1040px column (admin previews stay their row's width); it fetches
`GET /api/announcements?locations=…` and refetches only when the joined value
changes, so callers can pass an array literal. Each placement is keyed on the
session so signing in or out refetches: `/` keys its own, and every other page goes
through `SessionAnnouncementBanners`, which also waits for the session to load so a
signed-in visitor never fetches the signed-out set first. Where banners render:

| Route | Locations |
|---|---|
| `/` | `home` signed out, `dashboard` signed in |
| `/login` | `login` |
| `/decks` (redirects to your decks or `/login`), `/decks/[deckId]` | `deck_pages` |
| `/cube/[id]` and every tab under it | `cube_pages` |
| `/[username]`, `/[username]/decks`, `/[username]/cubes` | `own_profile` + `all_profiles` when `is_self`, else `all_profiles` |
| `/inbox` (and `/invites`, a server redirect to it) | `inbox` |
| `/settings` | `settings` |

The cube tabs share one placement, in `cube/[id]/layout.tsx` above the cube header:
`CubeAnnouncementBanners` picks the locations from the path, so no cube page places
its own stack. It maps `/cube/[id]/decks/[deckId]` to `cube_pages` + `deck_pages`,
but `next.config.mjs` redirects that path to `/decks/[deckId]` before the layout
renders, so in practice a cube deck link shows the `deck_pages` set.

Deliberately none: `/admin/**`, `/decks/new`, `/decks/[deckId]/edit`,
`/cube/[id]/decks/new`, `/cube/[id]/decks/[deckId]/edit` (the layout renders nothing
for either) and `/collections/new`. Forms and site administration stay clear of
banners.

Admins manage banners at `/admin/announcements` (`AnnouncementAdminList`,
`AnnouncementEditor`). Every preview there, in the list and in the editor, is the
same `AnnouncementBanner` in `preview` mode, so it can't drift from what the pages show.
The editor's audiences and locations are checkboxes kept in the server's enum order
(`inEnumOrder`), with **Everyone** / **Signed in** shortcuts; Save waits for at least
one of each. `LOCATION_REACHABLE_BY` records which groups can ever open each page
type, and `unreachableLocations` drives a warning that never blocks Save: one line per
location no chosen group can reach, or "This banner will never show" when that is all
of them. The list sums each banner up as "Everyone · Deck pages, Cube pages", naming a
shortcut when the set is exactly one and "All locations" when all nine are ticked.
Reordering is native HTML5 drag and drop plus ↑/↓ buttons (drag and drop does
nothing on touch or from a keyboard); the new order is applied optimistically and
reverted if `PUT /admin/announcements/order` fails.

External: Scryfall only.
