// Windowed lists: a long list draws only the rows near what is on screen,
// with empty space above and below standing in for the rest, so a table
// of 50,000 rows scrolls like one of 50. Rows have one height.

/**
 * The rows to draw.
 * @param {{ scrollTop: number, viewH: number, offset: number, count: number, rowH: number, overscan?: number }} v
 *   scrollTop and viewH of the box that scrolls; offset: where the list
 *   starts inside that box's content; count: how many rows
 * @returns {{ start: number, end: number, padTop: number, padBottom: number }}
 *   rows [start, end), and the space to leave above and below them
 */
export function windowOf({ scrollTop, viewH, offset, count, rowH, overscan = 10 }) {
  const top = scrollTop - offset;
  const start = Math.max(0, Math.min(count, Math.floor(top / rowH) - overscan));
  const end = Math.max(start, Math.min(count, Math.ceil((top + viewH) / rowH) + overscan));
  return { start, end, padTop: start * rowH, padBottom: (count - end) * rowH };
}
