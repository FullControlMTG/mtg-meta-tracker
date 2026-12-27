// The engagement glyphs. Both are SVG in currentColor rather than emoji, so they take
// the surrounding text colour in either scheme and sit at the same size and weight.
export function EyeIcon() {
  return (
    <svg className="engagement-icon" viewBox="0 0 16 16" aria-hidden="true">
      <path
        d="M1 8s2.5-5 7-5 7 5 7 5-2.5 5-7 5-7-5-7-5z"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinejoin="round"
      />
      <circle cx="8" cy="8" r="2" fill="currentColor" />
    </svg>
  );
}

export function StarIcon({ filled = false }: { filled?: boolean }) {
  return (
    <svg className="engagement-icon" viewBox="0 0 16 16" aria-hidden="true">
      <path
        d="M8 1.5l1.9 4.1 4.5.5-3.4 3 1 4.4L8 11.3l-4 2.2 1-4.4-3.4-3 4.5-.5z"
        fill={filled ? "currentColor" : "none"}
        stroke="currentColor"
        strokeWidth="1.3"
        strokeLinejoin="round"
      />
    </svg>
  );
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;

// "👁 N · ★ N" for tiles and headers. Read-only; the star toggle is StarButton.
// role="img" because an aria-label on a bare span is ignored, and the glyphs are
// aria-hidden, so a screen reader would otherwise hear two unlabelled numbers.
export function EngagementStats({ views, stars }: { views: number; stars: number }) {
  const label = `${plural(views, "view")} · ${plural(stars, "star")}`;
  return (
    <span className="engagement-stats" role="img" title={label} aria-label={label}>
      <span className="engagement-stat">
        <EyeIcon />
        {views}
      </span>
      <span className="engagement-sep" aria-hidden="true">
        ·
      </span>
      <span className="engagement-stat">
        <StarIcon />
        {stars}
      </span>
    </span>
  );
}
