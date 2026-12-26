import { useCallback, useState } from "react";

/** BAND_KEY is the localStorage key of a large map's open libraries band. */
export const BAND_KEY = "graphvein.map-libraries.v1";

function read(): boolean {
  try {
    return window.localStorage.getItem(BAND_KEY) === "open";
  } catch {
    return false;
  }
}

/** useBandOpen is whether this browser's large maps show the libraries. */
export function useBandOpen(): [boolean, (open: boolean) => void] {
  const [open, setOpen] = useState(read);
  const set = useCallback((v: boolean) => {
    setOpen(v);
    try {
      window.localStorage.setItem(BAND_KEY, v ? "open" : "closed");
    } catch {
      // Without storage the choice holds for this visit.
    }
  }, []);
  return [open, set];
}
