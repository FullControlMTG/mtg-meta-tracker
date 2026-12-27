"use client";

import { useEffect, useState } from "react";
import { useSession } from "@/components/SessionProvider";
import { StarIcon } from "@/components/EngagementStats";

// The star toggle on a deck or cube page. The flip shows at once and rolls back if
// onToggle (setDeckStar / setCubeStar) resolves false. A signed-out visitor gets the
// count alone, not a button; `disabled` is for an owner, who cannot star their own.
export function StarButton({
  starred,
  count,
  disabled = false,
  onToggle,
}: {
  starred: boolean;
  count: number;
  disabled?: boolean;
  onToggle: (next: boolean) => Promise<boolean>;
}) {
  const { me } = useSession();
  const [state, setState] = useState({ starred, count });
  const [busy, setBusy] = useState(false);

  // A router.refresh() re-renders the page with the saved values; follow them.
  useEffect(() => setState({ starred, count }), [starred, count]);

  if (me === null) {
    return (
      <span className="star-button star-button--static" title="Sign in to star">
        <StarIcon />
        {count}
      </span>
    );
  }

  async function toggle() {
    const prev = state;
    const next = !prev.starred;
    setBusy(true);
    setState({ starred: next, count: Math.max(0, prev.count + (next ? 1 : -1)) });
    const ok = await onToggle(next);
    if (!ok) setState(prev);
    setBusy(false);
  }

  return (
    <button
      type="button"
      className="star-button"
      aria-pressed={state.starred}
      // Still loading the session counts as disabled: a click before we know who is
      // asking would only come back a 401.
      disabled={disabled || busy || me === undefined}
      title={disabled ? "You can't star your own" : state.starred ? "Unstar" : "Star"}
      onClick={() => void toggle()}
    >
      <StarIcon filled={state.starred} />
      {state.count}
    </button>
  );
}
