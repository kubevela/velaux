/** HarbourSign is what the harbour's board says, line by line, and the whole name for hover. */
export type HarbourSign = { lines: string[]; title: string };

// perLine is how many characters the board's fixed width holds on a line.
export const perLine = 18;

// wrap fills lines of up to perLine characters a word at a time, breaking a
// word only when it alone is longer than a line.
function wrap(text: string): string[] {
  const lines: string[] = [];
  let line = '';
  for (const word of text.split(' ')) {
    const joined = line ? line + ' ' + word : word;
    if (joined.length <= perLine) {
      line = joined;
      continue;
    }
    if (line) {
      lines.push(line);
    }
    let rest = word;
    while (rest.length > perLine) {
      lines.push(rest.slice(0, perLine));
      rest = rest.slice(perLine);
    }
    line = rest;
  }
  if (line) {
    lines.push(line);
  }
  return lines;
}

/**
 * harbourSign is the board for a hub's display name: one line where it fits,
 * two where it does not, and past two the second line ends at its last whole
 * word with an ellipsis. With no name yet, the board is blank.
 */
export function harbourSign(name: string): HarbourSign {
  const title = name.trim().replace(/\s+/g, ' ');
  if (!title) {
    return { lines: [], title: '' };
  }
  const lines = wrap(title);
  if (lines.length <= 2) {
    return { lines, title };
  }
  const rest = title.slice(lines[0].length).trimStart();
  let cut = rest.slice(0, perLine - 1);
  const lastSpace = cut.lastIndexOf(' ');
  if (rest[perLine - 1] !== ' ' && lastSpace > 0) {
    cut = cut.slice(0, lastSpace);
  }
  return { lines: [lines[0], cut.trimEnd() + '…'], title };
}
