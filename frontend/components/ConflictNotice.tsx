import type { ReactNode } from "react";
import {
  ApiError,
  type ConfirmRequiredDetails,
  type InvalidFieldDetails,
  type NotInPoolDetails,
  type PinInvalidDetails,
  type PinLimitDetails,
  type PrivacyConflictDetails,
  type PoolViolation,
} from "@/lib/api";

// Renders a failed save as something the user can act on. A structured §C3 error
// becomes a heading and a list of what to fix; anything else — a legacy `{error}`, a
// network failure — falls back to its message, so a form can hand every caught error
// here and never needs its own branch.
export function ConflictNotice({ error }: { error: unknown }) {
  if (error === null || error === undefined) return null;
  if (!(error instanceof ApiError) || !error.code || !error.details) {
    const msg = error instanceof Error ? error.message : String(error);
    return (
      <div className="conflict-notice" role="alert">
        <p className="conflict-notice-title">{msg}</p>
      </div>
    );
  }
  const { title, items } = describe(error);
  return (
    <div className="conflict-notice" role="alert">
      <p className="conflict-notice-title">{title}</p>
      {items.length > 0 && (
        <ul className="conflict-notice-list">
          {items.map((item, i) => (
            <li key={i}>{item}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

function describe(e: ApiError): { title: string; items: ReactNode[] } {
  switch (e.code) {
    case "privacy_conflict": {
      const d = e.details as PrivacyConflictDetails;
      return {
        title: "This change would break a privacy rule. Fix these first:",
        items: (d.conflicts ?? []).map((c) =>
          c.kind === "private_collection"
            ? `It's filed under the private cube "${c.cube_name}". Remove it from that cube, or make the cube public.`
            : "It's pinned to your profile. Unpin it before making it private.",
        ),
      };
    }
    case "confirm_required": {
      const { impact } = e.details as ConfirmRequiredDetails;
      const items: ReactNode[] = [];
      const decks = impact?.decks ?? [];
      if (decks.length > 0) {
        items.push(
          `${plural(decks.length, "deck")} will become private: ` +
            decks.map((d) => `${d.name} (${d.owner_username})`).join(", "),
        );
      }
      if (impact?.deck_pins_removed) {
        items.push(`${plural(impact.deck_pins_removed, "deck pin")} will be removed`);
      }
      if (impact?.cube_pins_removed) {
        items.push(`${plural(impact.cube_pins_removed, "cube pin")} will be removed`);
      }
      if (impact?.users_notified) {
        items.push(`${plural(impact.users_notified, "user")} will be notified`);
      }
      return { title: "Making this cube private will:", items };
    }
    case "not_in_pool": {
      const d = e.details as NotInPoolDetails;
      return {
        title: `These cards aren't in the pool of "${d.cube_name}":`,
        items: (d.cards ?? []).map(poolLine),
      };
    }
    case "not_member":
      return {
        title: "The deck's owner isn't a member of that cube, so it can't be filed there.",
        items: [],
      };
    case "pin_limit": {
      const d = e.details as PinLimitDetails;
      return {
        title: `You can pin at most ${d.max_decks} decks and ${d.max_cubes} cubes.`,
        items: [],
      };
    }
    case "pin_invalid": {
      const d = e.details as PinInvalidDetails;
      return { title: e.message, items: [pinReason(d)] };
    }
    case "invalid_field": {
      const d = e.details as InvalidFieldDetails;
      return { title: e.message, items: [`${d.field}: ${fieldReason(d.reason)}`] };
    }
    default:
      return { title: e.message, items: [] };
  }
}

function poolLine(c: PoolViolation): string {
  switch (c.reason) {
    case "quantity":
      return `${c.name}: ${c.requested ?? "?"} requested, ${c.available ?? 0} in the pool`;
    case "unresolved":
      return `${c.name}: not a recognized card`;
    default:
      return `${c.name}: not in the pool`;
  }
}

function pinReason(d: PinInvalidDetails): string {
  const what = d.kind === "deck" ? "deck" : "cube";
  switch (d.reason) {
    case "not_found":
      return `That ${what} no longer exists.`;
    case "not_owner":
      return "You can only pin your own decks.";
    case "not_member":
      return "You can only pin cubes you're a member of.";
    case "private":
      return `Only public ${what}s can be pinned.`;
  }
}

const FIELD_REASONS: Record<string, string> = {
  host_not_allowed: "that site isn't on the allowed list",
  not_https: "must be an https:// link",
  too_long: "too long",
  too_many: "too many entries",
  required: "required",
  reserved: "that name is reserved",
  unknown_avatar: "not one of the preset avatars",
};
function fieldReason(reason: string): string {
  return FIELD_REASONS[reason] ?? reason;
}

function plural(n: number, noun: string): string {
  return `${n} ${noun}${n === 1 ? "" : "s"}`;
}
