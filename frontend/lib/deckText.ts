import { announcementLength } from "./announcements";

// Limits on a deck's description and primer, mirroring DeckDescriptionMaxLen and
// DeckPrimerMaxLen in backend/internal/domain/decklist_text.go; change both together.
export const DECK_DESCRIPTION_MAX_LEN = 256;
export const DECK_PRIMER_MAX_LEN = 5000;

// The server measures both the way it measures an announcement: code points of the
// trimmed raw source, markdown syntax included, so an emoji counts as one.
export const deckTextLength = announcementLength;
