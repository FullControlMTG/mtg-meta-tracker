"use client";

import { useEffect, useState } from "react";
import { Markdown } from "@/components/Markdown";
import { Modal } from "@/components/Modal";
import type { CardRef } from "@/lib/api";

const HASH = "#primer";

// The deck's primer, behind a button on the deck page: the decklist stays the page, and
// the primer opens over it. `#primer` is a shareable deep link — loading it opens the
// overlay, and opening or closing rewrites the hash with replaceState, so the overlay
// never adds a history entry (Back leaves the deck, not the primer).
export function DeckPrimer({
  deckName,
  primer,
  cardRefs,
}: {
  deckName: string;
  primer: string;
  cardRefs: CardRef[];
}) {
  const [open, setOpen] = useState(false);

  // From an effect: the hash never reaches the server. hashchange covers an in-page
  // `#primer` link, which only changes the hash.
  useEffect(() => {
    const sync = () => window.location.hash === HASH && setOpen(true);
    sync();
    window.addEventListener("hashchange", sync);
    return () => window.removeEventListener("hashchange", sync);
  }, []);

  const setHash = (hash: string) => {
    const { pathname, search } = window.location;
    window.history.replaceState(window.history.state, "", pathname + search + hash);
  };
  const show = () => {
    setHash(HASH);
    setOpen(true);
  };
  const close = () => {
    setHash("");
    setOpen(false);
  };

  return (
    <>
      <button type="button" className="ghost-button" onClick={show}>
        Primer
      </button>
      <Modal open={open} onClose={close} title={`Primer — ${deckName}`} variant="sheet">
        <Markdown profile="block" source={primer} cardRefs={cardRefs} />
      </Modal>
    </>
  );
}
