// Row NE-R2: .env.production is a symlink (created by the tests).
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
