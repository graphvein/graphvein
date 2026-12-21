import { STATUS, CONFIG, ITEMS, LOCAL_ITEMS, ORIGIN_ITEMS, SPACED, SECRET, TWICE, ARG, RELATIVE, OPTIONAL, MISSING, INLINED } from '../utils/apis';

export function load() {
  fetch(STATUS);
  fetch(CONFIG, { method: 'POST' });
  fetch(ITEMS);
  fetch(LOCAL_ITEMS);
  fetch(ORIGIN_ITEMS);
  fetch(SPACED);
  fetch(SECRET);
  fetch(TWICE);
  fetch(ARG);
  fetch(RELATIVE);
  fetch(OPTIONAL);
  fetch(MISSING);
}

// Rendered per request (no prerendering at build): the oracle reads the
// values the compiler inlined from the client bundle.
export function getServerSideProps() {
  return { props: {} };
}

export default function Page() {
  globalThis.__t125Inlined = INLINED;
  return null;
}
