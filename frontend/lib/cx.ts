// Joins class names, dropping the empty ones, so an omitted className adds nothing.
export function cx(...names: (string | false | undefined)[]): string {
  return names.filter(Boolean).join(" ");
}
