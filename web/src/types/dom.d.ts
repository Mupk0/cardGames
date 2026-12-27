export {};

declare global {
  interface HTMLElement {
    _dropHandlersAdded?: boolean;
    _dragoverHandler?: (e: DragEvent) => void;
    _dragleaveHandler?: (e: DragEvent) => void;
    _dropHandler?: (e: DragEvent) => void;
  }
}
