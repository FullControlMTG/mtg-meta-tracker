import Link from "next/link";
import {
  apiGetOptional,
  type CardStat,
  type ColorStat,
  type ColorTrendPoint,
  type Overview,
} from "@/lib/api";
import { COLORS } from "@/lib/colors";
import { CardStatsTable } from "@/components/CardStatsTable";
import { ColorTrendChart } from "@/components/ColorTrendChart";
import { UNDEFEATED_TERMS, deckListHref } from "@/lib/deckQuery";
import { RadarChart, type RadarAxis } from "@/components/RadarChart";
import { StatTile } from "@/components/StatTile";
import { num, pct } from "@/lib/format";
import { cx } from "@/lib/cx";
import { AutoGrid, Stack } from "@/components/layout";
import styles from "./page.module.css";

// The cube's overview: headline counters and the analytics breakdown. Access is gated
// by the layout, which 404s a non-member before this renders.
export const revalidate = 3600;

const share = (count: number, total: number) => (total > 0 ? count / total : null);

// single_color facet → one radar axis per color; a 2-color deck counts on both axes.
function colorAxes(stats: ColorStat[], totalDecks: number): RadarAxis[] {
  const byKey = new Map(stats.filter((s) => s.facet === "single_color").map((s) => [s.facet_key, s]));
  return COLORS.map((c) => {
    const decks = byKey.get(c.bit)?.deck_count ?? 0;
    const s = share(decks, totalDecks);
    return { key: c.code, label: c.name, value: decks, hex: c.hex, share: s, note: `${pct(s, 0)} of decks play ${c.name}` };
  });
}

function splashAxes(stats: ColorStat[], totalDecks: number): RadarAxis[] {
  const byKey = new Map(stats.filter((s) => s.facet === "splash_color").map((s) => [s.facet_key, s]));
  return COLORS.map((c) => {
    const decks = byKey.get(c.bit)?.deck_count ?? 0;
    const s = share(decks, totalDecks);
    return { key: c.code, label: c.name, value: decks, hex: c.hex, share: s, note: `${pct(s, 0)} of decks splash ${c.name}` };
  });
}

function colorCountAxes(stats: ColorStat[], totalDecks: number): RadarAxis[] {
  const byKey = new Map(stats.filter((s) => s.facet === "color_count").map((s) => [s.facet_key, s]));
  return [1, 2, 3, 4, 5].map((n) => {
    const decks = byKey.get(n)?.deck_count ?? 0;
    const s = share(decks, totalDecks);
    return { key: String(n), label: n === 1 ? "Mono" : `${n} colors`, value: decks, share: s, note: `${pct(s, 0)} of meta plays ${n === 1 ? "one color" : `${n} colors`}` };
  });
}

export default async function CubeOverviewPage({ params }: { params: { id: string } }) {
  const cubeId = params.id;

  const [overview, colors, trend, cards] = await Promise.all([
    apiGetOptional<Overview>(`/analytics/overview?cube=${cubeId}`, 3600),
    apiGetOptional<ColorStat[]>(`/analytics/colors?cube=${cubeId}`, 3600),
    apiGetOptional<ColorTrendPoint[]>(`/analytics/color-trend?cube=${cubeId}`, 3600),
    apiGetOptional<CardStat[]>(`/analytics/cards?cube=${cubeId}&limit=100`, 3600),
  ]);

  const colorStats = colors ?? [];
  const trendPoints = trend ?? [];
  const cardStats = cards ?? [];
  const meta = overview?.meta;
  const hasDecks = (meta?.total_decks ?? 0) > 0;

  if (!hasDecks) {
    return (
      <div className="card">
        <p>
          No decklists analyzed yet for this cube.{" "}
          <Link href={`/decks/new?collection=${cubeId}`}>Upload the first deck</Link> to populate the meta.
        </p>
      </div>
    );
  }

  return (
    <Stack gap="lg">
      <AutoGrid min="7rem" gap="sm">
        <StatTile value={String(meta!.total_games)} label="Matches played" />
        <StatTile value={String(meta!.total_decks)} label="Decks recorded" />
        <StatTile value={num(meta!.avg_cmc)} label="Avg. mana value" />
        <StatTile value={pct(meta!.power9_share, 0)} label="Decks playing Power 9" />
        {/* The deck list is already scoped to this cube, so no cube: term is needed. */}
        <StatTile
          value={String(meta!.undefeated_decks)}
          label="Undefeated decks"
          href={deckListHref(cubeId, UNDEFEATED_TERMS, { key: "record", dir: "desc" })}
        />
      </AutoGrid>

      <AutoGrid min="20rem">
        <Stack as="section" className="card" gap="sm">
          <h2>Color Breakdown</h2>
          <p className="muted">
            Percentage of decks playing each color. Does not include splash colors.
          </p>
          <RadarChart axes={colorAxes(colorStats, meta!.total_decks)} caption="Deck color distribution" />
        </Stack>

        <Stack as="section" className="card" gap="sm">
          <h2>Deck Colors</h2>
          <p className="muted">How many colors decks commit to one or more colors.</p>
          <RadarChart axes={colorCountAxes(colorStats, meta!.total_decks)} caption="Deck color choices distribution" />
        </Stack>

        <Stack as="section" className="card" gap="sm">
          <h2>Splashed Colors</h2>
          <p className="muted">
            Percentage of decks splashing each color (less than 10% representation).
          </p>
          <RadarChart axes={splashAxes(colorStats, meta!.total_decks)} caption="Decks splashing each color of the WUBRG pie" />
        </Stack>
      </AutoGrid>

      <Stack as="section" className="card" gap="sm">
        <h2>Color Share Over Time</h2>
        <p className="muted">
          Stacked percentages of each color&apos;s share of the meta, tracked over time. Splash
          colors are excluded.
        </p>
        <ColorTrendChart points={trendPoints} />
      </Stack>

      <Stack as="section" className="card" gap="sm">
        <h2>Cards</h2>
        <p className={cx("muted", styles.note)}>
          Most played first. Basic lands excluded — every deck plays them.
        </p>
        <CardStatsTable cards={cardStats} cubeId={cubeId} />
      </Stack>
    </Stack>
  );
}
