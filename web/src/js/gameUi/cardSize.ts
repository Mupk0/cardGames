// The cards in the hand are as large as those on the table, whose size follows from the place there: see game.css.

let sizes: ResizeObserver | undefined;

function fitHand([{ target }]: ResizeObserverEntry[]): void {
  const height = (target as HTMLElement).offsetHeight;
  const section = document.getElementById("gameSection");
  if (height > 0) section?.style.setProperty("--table-card", `${height}px`);
  else section?.style.removeProperty("--table-card"); // this table is gone
}

/** An invisible element as high as the cards next to it. The hand follows it until the next call. */
export function createCardSize(): HTMLElement {
  const size = document.createElement("div");
  size.className = "card-size";
  sizes ??= new ResizeObserver(fitHand);
  sizes.disconnect();
  sizes.observe(size);
  return size;
}
