// A text field's "n / max" counter, red once the text is over the limit. The caller
// passes its own count so each field measures the way its server does. Point the
// field's aria-describedby at `id`.
export function CharCount({ id, length, max }: { id: string; length: number; max: number }) {
  return (
    <p
      id={id}
      className="muted char-count"
      style={length > max ? { color: "var(--bad)" } : undefined}
    >
      {length} / {max}
    </p>
  );
}
