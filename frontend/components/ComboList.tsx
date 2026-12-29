import { Fragment } from "react";
import Image from "next/image";
import type { Combo } from "@/lib/api";
import { scryfallCardUrl } from "@/lib/scryfall";
import { Cluster, Stack } from "@/components/layout";
import styles from "./ComboList.module.css";

// Two or three pieces at this width sit on one row inside the 1040px container,
// and a phone drops to one per row rather than shrinking them past reading size.
const PIECE_W = 168;
const PIECE_H = Math.round((PIECE_W * 88) / 63); // MTG card aspect ratio

// The combos a deck assembles, each spelled out as its pieces. Named sets of cards the
// cube owner configured; the pieces are shown rather than only listed because "Thassa's
// Oracle + Demonic Consultation" means nothing to a reader who hasn't met the cards.
//
// missingCardIds, when given, marks pieces that are NOT in the cube pool — a red glow
// and a "Not active in cube" label on hover. Presence is never signalled; a piece in the
// pool looks like an ordinary card, and the reader assumes it belongs.
export function ComboList({
  combos,
  missingCardIds,
  title,
}: {
  combos: Combo[];
  missingCardIds?: Set<string>;
  // A section heading, e.g. "Combos" on a deck page. Omitted where the surrounding UI
  // already labels the list (the cube's Combos tab).
  title?: string;
}) {
  if (combos.length === 0) return null;

  return (
    <Stack as="section" gap="sm">
      {title && (
        <h2 className={styles.title}>
          {title}{" "}
          <span className={`muted ${styles.count}`}>
            ({combos.length})
          </span>
        </h2>
      )}
      {/* Each combo is a one-line row heading its description and pieces. The pieces stay
          underneath at reading size, so the li rather than the row carries the divider:
          the line goes under the whole combo, not between its name and its cards. */}
      <ul className="row-list">
        {combos.map((combo) => (
          <Stack as="li" gap="xs" key={combo.id} className={styles.combo}>
            <div className={`row ${styles.head}`}>
              <strong className="row-title" title={combo.name}>
                {combo.name}
              </strong>
              <span className="row-aside">{combo.cards.length} cards</span>
            </div>
            {/* Prose, and shown nowhere else, so it wraps rather than truncating out of
                reach of a touch screen. */}
            {combo.description && (
              <p className={`muted ${styles.description}`}>
                {combo.description}
              </p>
            )}
            <Cluster gap="sm">
              {combo.cards.map((c, i) => {
                const missing = missingCardIds?.has(c.card_id) ?? false;
                const href = scryfallCardUrl(c);
                const inner = (
                  <>
                    <Image
                      src={`/api/cards/${c.card_id}/image`}
                      alt={c.card_name}
                      width={PIECE_W}
                      height={PIECE_H}
                      className={styles.pieceImage}
                      unoptimized
                    />
                    {missing && <span className="combo-missing">Not active in cube</span>}
                  </>
                );
                return (
                  <Fragment key={c.card_id}>
                    {/* The pieces read as "A + B (+ C)"; the sign is decoration. */}
                    {i > 0 && (
                      <span className={`muted ${styles.plus}`} aria-hidden>
                        +
                      </span>
                    )}
                    {href ? (
                      <a
                        className={`combo-piece${missing ? " missing" : ""}`}
                        href={href}
                        target="_blank"
                        rel="noopener noreferrer"
                        title={missing ? `${c.card_name} — not active in cube` : c.card_name}
                      >
                        {inner}
                      </a>
                    ) : (
                      <div
                        className={`combo-piece${missing ? " missing" : ""}`}
                        title={missing ? `${c.card_name} — not active in cube` : c.card_name}
                      >
                        {inner}
                      </div>
                    )}
                  </Fragment>
                );
              })}
            </Cluster>
          </Stack>
        ))}
      </ul>
    </Stack>
  );
}
