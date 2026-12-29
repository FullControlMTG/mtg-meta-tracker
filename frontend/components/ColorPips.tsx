import { identityColors, identityString } from "@/lib/colors";
import styles from "./ColorPips.module.css";

// Stacked mana pips for a deck's color identity, with the letter code beside.
//
// `splash` are the colors the deck only splashes (see domain.InferDeckColors).
// They are not the deck's colors, so they render smaller and faded, after the real
// ones, and lowercase in the code: a Selesnya deck with two red cards reads "WG r",
// not "WRG".
export function ColorPips({
  bits,
  splash = 0,
  showCode = false,
  dense = false,
}: {
  bits: number;
  splash?: number;
  showCode?: boolean;
  // For a one-line table row: the pips never wrap, and the letter code drops on a
  // phone (it stays on the deck's page) instead of falling under them.
  dense?: boolean;
}) {
  const cs = identityColors(bits);
  const ss = splash === 0 ? [] : identityColors(splash);
  return (
    // Wraps rather than sets a floor: in a narrow table cell the code drops under the
    // pips instead of forcing the column wider than the card it sits in. The pips
    // themselves stay on one line — they are the identity, and half of WUBRG is a lie.
    <span className={`${styles.pips} ${dense ? styles.dense : ""}`}>
      <span className={styles.group}>
        {/* The pip's colour is data; everything else is the stylesheet's. */}
        {cs.map((c) => (
          <span
            key={c.code}
            title={c.name}
            className={styles.pip}
            style={{ background: c.hex }}
          />
        ))}
        {ss.map((c) => (
          <span
            key={c.code}
            title={`${c.name} (splash)`}
            className={`${styles.pip} ${styles.splash}`}
            style={{ background: c.hex }}
          />
        ))}
      </span>
      {showCode && (
        <span className={`${styles.code} ${dense ? "hide-mobile" : ""}`}>
          {cs.map((c) => c.code).join("")}
          {ss.length > 0 && (
            <span className="muted"> {identityString(splash).toLowerCase()}</span>
          )}
        </span>
      )}
    </span>
  );
}
