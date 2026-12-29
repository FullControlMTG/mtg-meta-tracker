package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// Decklist board sections.
const (
	BoardMain  = "main"
	BoardSide  = "side"
	BoardMaybe = "maybe"
)

// Decklist lifecycle status.
const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusArchived = "archived"
)

// Decklist archetypes.
const (
	ArchetypeAggro    = "aggro"
	ArchetypeControl  = "control"
	ArchetypeMidrange = "midrange"
	ArchetypeTempo    = "tempo"
	ArchetypeCombo    = "combo"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	Email        *string   `json:"email,omitempty"`
	DisplayName  string    `json:"display_name"`
	Bio          *string   `json:"bio,omitempty"`
	Avatar       *string   `json:"avatar,omitempty"`
	Role         string    `json:"role"`
	PasswordHash *string   `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Anonymous-safe view: omits email/hash. avatar is absent, not null, for the
// default avatar, matching the struct's omitempty and the frontend's avatar?: string.
func (u User) Public() map[string]any {
	out := map[string]any{
		"id":           u.ID,
		"username":     u.Username,
		"display_name": u.DisplayName,
		"bio":          u.Bio,
		"role":         u.Role,
		"created_at":   u.CreatedAt,
	}
	if u.Avatar != nil {
		out["avatar"] = *u.Avatar
	}
	return out
}

type Session struct {
	ID        string    `json:"-"`
	UserID    uuid.UUID `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Cube struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	OwnerID          *uuid.UUID `json:"owner_id,omitempty"` // null only for orphaned cubes (owner deleted)
	MoxfieldPublicID *string    `json:"moxfield_public_id,omitempty"`
	Description      *string    `json:"description,omitempty"`
	CardList         *string    `json:"card_list,omitempty"` // raw pasted decklist; source of truth for the pool
	DeckTag          string     `json:"deck_tag"`            // the tag that files a deck under this cube
	ContentHash      *string    `json:"-"`
	LastSyncedAt     *time.Time `json:"last_synced_at,omitempty"`
	// Public cubes are readable by anyone, signed out included; private ones by
	// members and admins only. See httpapi.requireCubeAccess.
	IsPublic bool `json:"is_public"`
	// Up to 3 pool cards whose art covers the cube's tile, in render order.
	FeaturedCardIDs []uuid.UUID `json:"featured_card_ids"`
	CreatedAt       time.Time   `json:"created_at"`
	// Kept by triggers (migration 0003), never written from Go.
	UpdatedAt time.Time `json:"updated_at"`
}

type Card struct {
	ScryfallID      uuid.UUID       `json:"scryfall_id"`
	OracleID        *uuid.UUID      `json:"oracle_id,omitempty"`
	Name            string          `json:"name"`
	ManaCost        *string         `json:"mana_cost,omitempty"`
	CMC             float64         `json:"cmc"`
	TypeLine        *string         `json:"type_line,omitempty"`
	OracleText      *string         `json:"oracle_text,omitempty"`
	Colors          int             `json:"colors"`
	ColorIdentity   int             `json:"color_identity"`
	Rarity          *string         `json:"rarity,omitempty"`
	Layout          *string         `json:"layout,omitempty"`
	ImageSmall      *string         `json:"image_small,omitempty"`
	ImageNormal     *string         `json:"image_normal,omitempty"`
	ImageArtCrop    *string         `json:"image_art_crop,omitempty"`
	SetCode         *string         `json:"set_code,omitempty"`
	CollectorNumber *string         `json:"collector_number,omitempty"`
	Raw             json.RawMessage `json:"-"`
}

type Decklist struct {
	ID uuid.UUID `json:"id"`
	// The cube whose deck_tag the deck carries; nil for a deck filed under none
	// (its cube was deleted). Derived from Tags on read, not stored: a deck is
	// filed into a cube by tag. On create it names the cube to file it under.
	CubeID *uuid.UUID `json:"cube_id,omitempty"`
	// The game format the deck was built for, one of Formats (see formats.go). The
	// list is checked on write only, so a value stored before it existed reads back.
	Format *string `json:"format,omitempty"`
	// Every collection the deck is filed under; a cube's tag is its deck_tag.
	Tags        []string  `json:"tags"`
	UserID      uuid.UUID `json:"user_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	// Markdown about the deck, up to DeckPrimerMaxLen. Only the deck detail reads it
	// (store.GetDecklist); listings leave it nil, so it never rides along on a tile.
	Primer        *string `json:"primer,omitempty"`
	ColorIdentity int     `json:"color_identity"`
	// The colors the deck merely splashes (see domain.InferDeckColors); disjoint
	// from ColorIdentity, and excluded from the meta's color analytics.
	SplashColors int     `json:"splash_colors"`
	Archetype    *string `json:"archetype,omitempty"`
	SourceURL    *string `json:"source_url,omitempty"`
	DecklistRaw  string  `json:"decklist_raw"`
	CardCount    int     `json:"card_count"`
	Status       string  `json:"status"`
	// Public decks are readable by anyone; see store.DeckReadable for who else
	// reads a private one.
	IsPublic bool `json:"is_public"`
	// Up to 3 main-board cards whose art covers the deck's tile, in render order.
	FeaturedCardIDs []uuid.UUID `json:"featured_card_ids"`

	// The date the deck was played, or nil (JSON null) when it has none. Optional: only
	// limited and collection decks use it; every deck is dated by CreatedAt and
	// UpdatedAt. A deck property, not part of its record, editable whether or not a
	// win/loss record was ever entered. A DATE column, so when set the time of day is
	// always midnight UTC and only the calendar day is meaningful.
	PlayedAt *time.Time `json:"played_at"`

	// Record (nullable / added after the fact).
	GamesPlayed     int        `json:"games_played"`
	Wins            int        `json:"wins"`
	Losses          int        `json:"losses"`
	EventName       *string    `json:"event_name,omitempty"`
	RecordUpdatedAt *time.Time `json:"record_updated_at,omitempty"`
	Winrate         *float64   `json:"winrate,omitempty"` // generated column

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DecklistCard struct {
	DecklistID uuid.UUID  `json:"decklist_id"`
	CardID     *uuid.UUID `json:"card_id,omitempty"`
	CardName   string     `json:"card_name"`
	Quantity   int        `json:"quantity"`
	IsResolved bool       `json:"is_resolved"`
	Board      string     `json:"board"`
}

type Job struct {
	ID       uuid.UUID       `json:"id"`
	Type     string          `json:"type"`
	Payload  json.RawMessage `json:"payload"`
	Status   string          `json:"status"`
	Attempts int             `json:"attempts"`
}
