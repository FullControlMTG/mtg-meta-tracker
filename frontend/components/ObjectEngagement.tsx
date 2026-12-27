"use client";

import { useEffect, useRef } from "react";
import {
  recordCubeView,
  recordDeckView,
  setCubeStar,
  setDeckStar,
  type Engagement,
} from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { EngagementStats, EyeIcon } from "@/components/EngagementStats";
import { StarButton } from "@/components/StarButton";

const views = (n: number) => `${n} view${n === 1 ? "" : "s"}`;

// Picked by a serializable `kind`, since the pages rendering this are server components
// and can't hand a client component functions.
const api = {
  deck: { recordView: recordDeckView, setStar: setDeckStar },
  cube: { recordView: recordCubeView, setStar: setCubeStar },
};

// The view count and star in the (server-rendered) header of a deck page or a cube's
// layout, and the view it records. The owner gets the counts alone: their visits never
// count and they can't star their own. Everyone else gets the view count beside the
// star; StarButton itself turns into a plain count for a signed-out visitor.
export function ObjectEngagement({
  kind,
  id,
  ownerId,
  engagement,
}: {
  kind: keyof typeof api;
  id: string;
  ownerId?: string; // absent for an orphaned cube: nobody is its owner
  engagement: Engagement;
}) {
  const { me } = useSession();
  const isOwner = !!me && !!ownerId && me.id === ownerId;
  const { recordView, setStar } = api[kind];
  useRecordView(id, me ? me.id : null, isOwner, recordView);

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
        onToggle={(next) => setStar(id, next)}
      />
    </span>
  );
}

// Records one view per mount, once the session says a signed-in non-owner is looking.
// The ref keeps the session's router.refresh() re-renders from sending more. In a cube
// layout the mount outlives tab switches, so that is one view per cube visit.
function useRecordView(
  id: string,
  viewerId: string | null,
  isOwner: boolean,
  recordView: (id: string) => Promise<void>,
) {
  const recorded = useRef<string | null>(null);
  useEffect(() => {
    if (!viewerId || isOwner || recorded.current === id) return;
    recorded.current = id;
    void recordView(id);
  }, [id, viewerId, isOwner, recordView]);
}
