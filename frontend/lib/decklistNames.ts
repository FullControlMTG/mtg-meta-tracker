// The main-board card names in a pasted list, for the deck form's featured-card
// picker. Mirrors backend/internal/decklist/parse.go's section, quantity and
// annotation rules so the picker offers exactly the names the save will match:
// offering a sideboard card would only earn a 400.

// Leading "2 ", "2x ", "x2 " quantity prefixes.
const QTY = /^(?:\d+\s*x?|x\s*\d+)\s+/;
// Trailing "*F*" / "*Foil*" markers.
const MARKER = /\s+\*[^*]*\*\s*$/;
// A trailing "(SET) 123" or bare "(SET)". End-anchored so a name that really
// contains parentheses survives.
const ANNOTATION = /\s+\([A-Za-z0-9]{2,6}\)(?:\s+\S+)?\s*$/;

type Board = "main" | "side" | "maybe";

// A line that only names a section, e.g. "Sideboard", "// Maybeboard", "SB:".
function sectionBoard(line: string): Board | null {
  const s = line.replace(/^[ \t:/#]+|[ \t:/#]+$/g, "").toLowerCase();
  if (s === "sideboard" || s === "sb") return "side";
  if (s === "maybeboard" || s === "maybe" || s === "considering") return "maybe";
  if (s === "deck" || s === "mainboard" || s === "main" || s === "commander") return "main";
  return null;
}

// mainBoardNames lists the list's main-board names in first-seen order, spelled as
// first written, de-duplicated case-insensitively like the backend's merge.
export function mainBoardNames(raw: string): string[] {
  let board: Board = "main";
  const seen = new Set<string>();
  const out: string[] = [];
  for (const rawLine of raw.split("\n")) {
    let line = rawLine.trim();
    if (line === "") continue;

    // "SB:" marks one sideboard entry without changing section.
    let lineBoard = board;
    if (line.slice(0, 3).toLowerCase() === "sb:") {
      lineBoard = "side";
      line = line.slice(3).trim();
    }

    const section = sectionBoard(line);
    if (section) {
      board = section;
      continue;
    }
    if (line.startsWith("//") || line.startsWith("#")) continue;

    const qty = QTY.exec(line);
    if (qty) line = line.slice(qty[0].length).trim();
    const name = line.replace(MARKER, "").trim().replace(ANNOTATION, "").trim();
    if (name === "" || lineBoard !== "main") continue;

    const key = name.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(name);
  }
  return out;
}
