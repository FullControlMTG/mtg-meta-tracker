# Glossary

## Magic: The Gathering terms

**Cube** — a hand-curated pool of cards, usually singleton, that a group drafts or
builds decks from repeatedly. In this app a cube is a **collection** of decks plus
that pool: its decks must be buildable from it (the pool subset check, see
[DESIGN.md](DESIGN.md#filing-a-deck-checks-it-against-the-pool)). Not a player's
card collection — the app doesn't track those.

**WUBRG** — the five colors of Magic, in their canonical order: White, Blue (U),
Black, Red, Green. The app's bitset, its display order, and its color-pie sorting
all follow it.

**Allied / enemy** — WUBRG is a cycle, and the two relationships between colors are
positions on it: neighbours are allied (WU, UB, BR, RG, GW), colors two apart are
enemies (WB, UR, BG, RW, GU). Five of each, ten two-color pairs in total.

**Guild / shard / wedge** — the named color combinations. A *guild* is any two
colors (Azorius, Rakdos); a *shard* is a color with both its allies (Esper, Jund);
a *wedge* is a color with both its enemies (Abzan, Mardu). Five shards and five
wedges make up the ten three-color combinations. `comboName` in `lib/colors.ts`
maps a bitset to its name; four- and five-color decks fall back to their letters,
because nobody says "Yore-Tiller". `ColorWheelGrid` is built on the fact that each
of these families is exactly five combinations — one turn of the color pie apart.

**Color identity** — Scryfall's field counting every colored mana symbol a card
*produces or references*, including in rules text. **Not** what this app uses for
deck colors: a Mox Sapphire has a blue color identity and would make a Selesnya
deck read as blue.

**Casting cost colors** — Scryfall's `colors` field: the colors in a card's mana
cost. This *is* what deck colors are derived from.

**Card colors** — the colors a card *is*: every face's colors, castable or not.
Etali, Primal Conqueror is cast for red but its back is green, so it is a
red-green card — it sorts with the multicolor cards, as it would in a Gruul
Commander deck. Differs from color identity, which also counts symbols in rules
text (an Azorius Signet is a WU identity but a colorless card).

**Splash** — a color a deck plays only incidentally. Here: a color appearing on
fewer than 10% of a deck's nonland cards (`domain.SplashThreshold`).

**Mana value / CMC** — the total cost of a card, ignoring color. Scryfall's `cmc`.

**DFC (double-faced card)** — a card with two faces. Subtypes matter to color
inference:
- *transform* — the back has no mana cost and is turned up, not cast. Its colors
  do **not** count toward a deck's colors, but **do** count toward the card's own
  colors (how it sorts).
- *modal DFC* — both faces have mana costs and either can be cast. Both count.
- *adventure*, *split* — two castable halves on one face. Both count.

**Mainboard / sideboard / maybeboard** — a decklist's sections. Only the mainboard
(`board = 'main'`) feeds color inference and analytics.

**Basic land** — Plains, Island, Swamp, Mountain, Forest. Excluded from card stats
and pair stats, because every deck plays them.

**Archetype** — a deck's strategic category. Constrained to a fixed enum here:
`aggro`, `control`, `midrange`, `tempo`, `combo`.

**Printing** — one specific publication of a card, addressed by set code plus
collector number. The app resolves lists to exact printings, so two printings of
one name are two `cards` rows.

**Scryfall** — the third-party card database this app resolves names and images
against. Not affiliated with the project.

**Moxfield** — a deck-building site. Its API blocks this app, so cube lists are
pasted rather than fetched; only a `publicId` is kept, for a display link.

## Project-specific terms

**Cast colors** — the app's name for the color bitset derived from casting costs:
`domain.PrintedColors.CastColors`. The one copy of the rule; ingest and the SQL
reads (via `store.printedColorsCol`) both call it.

**Group colors** — `domain.GroupColors`: the colors a card is *displayed* under,
which is a different question from its cast colors. A nonland groups by its card
colors (`domain.PrintedColors.CardColors`). A land groups by every color it relates
to — what it taps for, the basic types it has or fetches — because the colors a
land cares about are rarely in its cost.

**Deck tag** — a string in `decklists.tags` that files the deck under a collection.
A cube's is `cubes.deck_tag`, generated as `cube:<cube id>`; a cube's decks are the
ones carrying it. Tags are how decks reach cubes — there is no `decklists.cube_id`.

**Collection** — something a deck is filed under, by a tag in `decklists.tags`.
Today every collection is a cube. Deck responses list the readable ones as
`collections`, and the deck form picks them with `collection_ids`. A deck in no
collection is a **standalone deck**.

**Standalone deck** — a deck filed under no cube, the default. It resolves its list
against Scryfall only, and shows a "Standalone" chip where a filed deck shows its
cubes.

**Public / Private** — `is_public` on a cube or deck. Public: readable by anyone,
signed out included. Private: a cube is readable by its members and admins; a deck
by its owner, admins, and members of any cube it is filed under. New objects default
to public; everything from before migration `0003` is private. See
[DESIGN.md](DESIGN.md#visibility-model).

**Pin** — a deck or cube a user chose to show on their profile, in their order: up
to 15 of their own public decks and 3 public cubes they are a member of
(`profile_pinned_decks`, `profile_pinned_cubes`). A pin that stops being valid is
removed, never hidden.

**Notification** — a `notifications` row: a system message in a user's inbox, with
a `kind` (`pin_removed`, `deck_made_private`, `system`), a title, an optional body
and link, and `read_at`. Distinct from an invite, which the inbox also shows.

**Reserved username** — a name in `domain.ReservedUsernames` (whose existing
holders migrations `0003` and `0005` renamed) that no user may take, compared
case-insensitively, because profiles live at `/<username>` and such a name would
shadow an app route (`admin`, `collections`, `decks`, `inbox`, …).

**Format** — `decklists.format`, the game format a deck was built for: one value from
the fixed list in `domain.Formats` (standard, pioneer, …, limited, other), default
`limited`. Cube is **not** a format: a cube deck is `limited` or the format its pool
imitates (`vintage`, say), and filing under a cube puts no constraint on it.

**Owner** — the user who created a cube (`cubes.owner_id`); administers it (edit list,
sync, combos, invite, remove members). Distinct from a plain **member**.

**Member** — a user in `cube_members` for a cube: who may file decks under it, and
see it (decks, analytics, cards) while it is private. The owner is always also a
member; everyone else gets in only by accepting an invite. Site admins bypass it.

**Invite** — a `cube_invites` row inviting an existing user to join a cube. Owner/admin
creates it (by username); the invitee accepts/declines in their inbox (`/inbox`).
Accepting inserts the `cube_members` row. In-app only — there is no email.

**Inbox** — `/inbox`: the caller's pending invites plus their notifications. The
user dropdown badges the sum (`GET /me/inbox/unread`). `/invites` redirects here.

**Dashboard** — the signed-in root (`/`): a profile link, the caller's latest 10
decks and latest 5 cubes by last update, and pending invites. Has
no cube tab bar (those tabs belong to a cube, at `/cube/[id]`).

**Profile** — a user's public page at `/<username>`: display name, bio, avatar,
pronouns, location, social links, pins. Readable signed out. `/users/<username>`
301s there.

**Optional auth** — the `server.go` route tier for reads of cubes, decks, cards,
analytics, profiles and announcement banners: no session required, and the handler applies the visibility
rules itself.

**Facet** — a slicing of `color_stats`. Four exist: `exact_identity` (the 0–31
bitset), `single_color` (one color bit; decks *containing* it), `color_count`
(0–5), and `splash_color` (one color bit; decks *splashing* it). Splashes appear
in the last one and nowhere else.

**Run** — one execution of the analytics engine, a row in `analytics_runs`. Every
stat row is keyed by `run_id`. At most one run per cube is `is_current`; pages
read that one.

**Recompute** — the job (`recompute_analytics`) that re-derives deck colors for a
cube, aggregates every snapshot, writes a run, and promotes it.

**Content hash** — `cubes.content_hash`, a fingerprint of a cube's pasted list
(names, printings, quantities, plus `resolverVersion`). An unchanged hash skips
re-resolution entirely.

**Resolver version** — a constant in `internal/ingest` folded into the content
hash. Bumping it invalidates every stored fingerprint, forcing a re-resolve after
a change to how lists resolve.

**Unresolved** — a pasted name Scryfall could not match. Dropped from the pool but
recorded in `cube_sync_progress.unresolved` and shown on the admin page, so a typo
cannot silently shrink a cube.

**Card reference** — a `[[Card Name]]` in a deck's description or primer. Keyed by
its `ref_key` (the name trimmed, lower-cased, inner whitespace collapsed), resolved
on save like a list entry, and stored in `decklist_card_refs` only when it matched a
card; the frontend links it to Scryfall. Literal inside code; at most 100 per deck.

**Caller** — `appctx.Caller`, carried on every request `context.Context`: whether
the caller is public or authenticated, their user id, and their role. Authorization
predicates like `CanMutateOwned` read it.

**Bootstrap admin** — the first account, created from the `BOOTSTRAP_ADMIN_*` env
vars. They take effect only while the `users` table is empty. There is no public
signup; that admin creates everyone else.

**Revalidation webhook** — `POST /api/revalidate` on the frontend, called by the
backend with a shared secret after a recompute, triggering `revalidatePath` for
affected pages.

**Card fan** — the frontend's overlaid card-image layout (`CardFan`), used by both
cube pools and deck pages: images stacked with ~81% overlap so each title strip
peeks out, lifting on hover.

**Pip ring** — the `--pip-ring` CSS custom property, an outline applied to any
fill drawn in the MTG palette. White is a near-white and black a near-black, so
without it they disappear into one of the two surfaces.

**Combo** — a named set of two or more cards an admin registers for a cube
(`/admin/combos`). A deck whose *mainboard* plays every piece reports it on its
page, which is how a sub-archetype the five archetype tags cannot express gets
named. Matched on read rather than stored per deck, and on `oracle_id` rather than
printing — see [DESIGN.md](DESIGN.md#combos-are-matched-on-read-not-stored-per-deck).

**Piece** — one card of a combo, a `combo_cards` row. It points at the exact
printing the admin picked, which is what the previews under a deck render.

**Splash threshold** — `domain.SplashThreshold`, 0.10.

**Deck query** — the `field:value` filter language the deck table reads, defined in
`frontend/lib/deckQuery.ts`. Terms are ANDed, `-` negates one, a bare word searches
the deck name. Its `FIELDS` table is the list of what a deck can be filtered by, and
the panel's reference is generated from it. Any page can link into a filtered list
with `/cube/<id>/decks?q=…&sort=…&dir=…` (see `deckListHref`).

## Deployment terms

**Traefik** — the reverse proxy fronting production. The frontend container
carries its routing labels.

**Dev compose vs prod compose** — `docker-compose.dev.yml` is the local database
only (published port, named volume). `docker-compose.yml` is the production
deployment (Traefik, a NAS bind mount, no published DB port) and is not usable
locally. The dev file is deliberately not named `docker-compose.override.yml`,
which would silently merge into the production `docker compose up`.
