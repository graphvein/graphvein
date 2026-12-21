// Row NE-1: a phase function the config forms read.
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
