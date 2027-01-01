// The one tooltip of the layered map, in the look of the app's tooltip. The
// map holds several hundred texts with one: a tooltip element for each would
// make every selection slower. It follows the pointer and the keyboard focus
// (data-tip on the element), and lies over the map, so nothing moves.

import { useEffect, useRef, type RefObject } from "react";
import { createPortal } from "react-dom";

export function MapTip({ root }: { root: RefObject<HTMLElement | null> }) {
  const tip = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = root.current;
    const box = tip.current;
    if (el === null || box === null) return;
    const hide = () => {
      box.style.display = "none";
    };
    const showAt = (target: Element | null, x: number, y: number) => {
      const text = target instanceof Element ? target.closest<HTMLElement | SVGElement>("[data-tip]")?.dataset.tip : undefined;
      if (text === undefined || text === "") {
        hide();
        return;
      }
      box.textContent = text;
      box.style.display = "block";
      const r = box.getBoundingClientRect();
      box.style.left = `${String(Math.max(8, Math.min(x, window.innerWidth - r.width - 8)))}px`;
      box.style.top = `${String(y + r.height + 8 > window.innerHeight ? Math.max(8, y - r.height - 26) : y)}px`;
    };
    const over = (e: MouseEvent) => {
      showAt(e.target instanceof Element ? e.target : null, e.clientX + 12, e.clientY + 16);
    };
    const focus = (e: FocusEvent) => {
      if (!(e.target instanceof Element) || !e.target.matches(":focus-visible")) return;
      const r = e.target.getBoundingClientRect();
      // A card's own tooltip is the one of its name.
      showAt(e.target.matches("[data-tip]") ? e.target : e.target.querySelector(".gvl-nm"), r.left, r.bottom + 6);
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") hide();
    };
    el.addEventListener("mouseover", over);
    el.addEventListener("mouseleave", hide);
    el.addEventListener("mousedown", hide);
    el.addEventListener("focusin", focus);
    el.addEventListener("focusout", hide);
    window.addEventListener("keydown", key);
    return () => {
      el.removeEventListener("mouseover", over);
      el.removeEventListener("mouseleave", hide);
      el.removeEventListener("mousedown", hide);
      el.removeEventListener("focusin", focus);
      el.removeEventListener("focusout", hide);
      window.removeEventListener("keydown", key);
    };
  }, [root]);
  return createPortal(
    <div ref={tip} role="tooltip" className="pointer-events-none fixed z-50 max-w-[380px] rounded-md bg-foreground px-3 py-1.5 text-xs leading-[1.45] whitespace-pre-line text-background [overflow-wrap:anywhere]" style={{ display: "none" }} data-testid="map-tip" />,
    document.body,
  );
}
