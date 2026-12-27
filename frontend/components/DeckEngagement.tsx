"use client";

import { useEffect, useRef } from "react";
import { recordDeckView, setDeckStar, type Engagement } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { EngagementStats, EyeIcon } from "@/components/EngagementStats";
import { StarButton } from "@/components/StarButton";

const views = (n: number) => `${n} view${n === 1 ? "" : "s"}`;

// The view count and star on the (server-rendered) deck page, and the view it records.
// The owner gets the counts alone: their visits never count and they can't star their
// own deck. Everyone else gets the view count beside the star; StarButton itself turns
// into a plain count for a signed-out visitor.
export function DeckEngagement({
  deckId,
  ownerId,
  engagement,
}: {
  deckId: string;
  ownerId: string;
  engagement: Engagement;
}) {
  const { me } = useSession();
  const isOwner = !!me && me.id === ownerId;
  useRecordView(deckId, me ? me.id : null, isOwner);

  if (isOwner) {
    return <EngagementStats views={engagement.view_count} stars={engagement.star_count} />;
  }
  return (
    <span className="engagement-stats">
      <span
        className="engagement-stat"
        role="img"
        title={views(engagement.view_count)}
        aria-label={views(engagement.view_count)}
      >
        <EyeIcon />
        {engagement.view_count}
      </span>
      <StarButton
        starred={engagement.starred}
        count={engagement.star_count}
        onToggle={(next) => setDeckStar(deckId, next)}
      />
    </span>
  );
}

// Records one view per page load, once the session says a signed-in non-owner is
// looking. The ref keeps the session's router.refresh() re-renders from sending more.
function useRecordView(deckId: string, viewerId: string | null, isOwner: boolean) {
  const recorded = useRef<string | null>(null);
  useEffect(() => {
    if (!viewerId || isOwner || recorded.current === deckId) return;
    recorded.current = deckId;
    void recordDeckView(deckId);
  }, [deckId, viewerId, isOwner]);
}
