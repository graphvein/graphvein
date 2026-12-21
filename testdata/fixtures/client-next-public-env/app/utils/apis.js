// Rows NE-1 to NE-D: the owncast shape and the refusals.
export const NEXT_PUBLIC_API_HOST = process.env.NEXT_PUBLIC_API_HOST;
const API_LOCATION = `${NEXT_PUBLIC_API_HOST}api/admin/`;
export const STATUS = `${API_LOCATION}status`;
export const CONFIG = `${API_LOCATION}config`;
export const ITEMS = `${process.env.NEXT_PUBLIC_BASE}/items`;
export const LOCAL_ITEMS = `${process.env.NEXT_PUBLIC_LOCAL}/items`;
export const ORIGIN_ITEMS = `${process.env.NEXT_PUBLIC_ORIGIN}api/items`;
export const SPACED = `${process.env.NEXT_PUBLIC_SPACED}items`;
export const SECRET = `${process.env.NEXT_PUBLIC_SECRET_TOKEN}items`;
export const TWICE = `${process.env.NEXT_PUBLIC_TWICE}/items`;
export const ARG = `${process.env.NEXT_PUBLIC_BUILT_ARG}/items`;
export const RELATIVE = `${process.env.NEXT_PUBLIC_RELATIVE}items`;
export const OPTIONAL = `${process.env?.NEXT_PUBLIC_API_HOST}api/admin/status`;
export const MISSING = `${process.env.NEXT_PUBLIC_MISSING}api/admin/status`;
// What `next build` inlined, rendered by the page for the oracle.
export const INLINED = {
  API_HOST: process.env.NEXT_PUBLIC_API_HOST,
  BASE: process.env.NEXT_PUBLIC_BASE,
  LOCAL: process.env.NEXT_PUBLIC_LOCAL,
  ORIGIN: process.env.NEXT_PUBLIC_ORIGIN,
  TWICE: process.env.NEXT_PUBLIC_TWICE,
  RELATIVE: process.env.NEXT_PUBLIC_RELATIVE,
  MISSING: process.env.NEXT_PUBLIC_MISSING,
};
