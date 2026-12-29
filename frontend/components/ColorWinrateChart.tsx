"use client";

import type { CSSProperties } from "react";
import { type ColorStat } from "@/lib/api";
import { colorByBit } from "@/lib/colors";
import { pct } from "@/lib/format";
import { cx } from "@/lib/cx";
import { Stack } from "@/components/layout";
import styles from "./ColorWinrateChart.module.css";

// Horizontal winrate bars for the single_color facet — one bar per WUBRG color,
// each in its mana color, with the winrate direct-labeled (relief rule) so the
// lighter hues never rely on color-contrast alone.
export function ColorWinrateChart({ stats }: { stats: ColorStat[] }) {
  const rows = stats
    .filter((s) => s.facet === "single_color")
    .sort((a, b) => a.facet_key - b.facet_key);

  if (rows.length === 0) return <p className="muted">No color data.</p>;

  return (
    <Stack gap="sm">
      {rows.map((s) => {
        const c = colorByBit(s.facet_key);
        const wr = s.winrate ?? 0;
        // The bar's length and hue are the data; everything else is the stylesheet's.
        const bar = { "--pct": `${Math.max(wr * 100, 1)}%`, background: c.hex } as CSSProperties;
        return (
          <div key={s.facet_key} className={styles.row}>
            <span className={cx("muted", styles.label)}>{c.name}</span>
            <div className={styles.track}>
              <div className={styles.bar} style={bar} />
            </div>
            <span className={styles.value}>
              {pct(s.winrate)} <span className={cx("muted", styles.count)}>({s.deck_count})</span>
            </span>
          </div>
        );
      })}
    </Stack>
  );
}
