import { label } from './lib/shared';

// A TSX file is a browser root.
export function Widget() {
  return <span>{label(' orders ')}</span>;
}
