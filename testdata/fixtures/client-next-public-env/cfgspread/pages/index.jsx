// Row NE-R1: the config spreads an imported repository module, which defines env.
export function load() {
  return fetch(`${process.env.NEXT_PUBLIC_BASE}/items`);
}

// Rendered per request: the oracle reads the inlined value from the
// client bundle.
export function getServerSideProps() {
  return { props: {} };
}

export default function Page() {
  globalThis.__t125Inlined = { BASE: process.env.NEXT_PUBLIC_BASE };
  return null;
}
