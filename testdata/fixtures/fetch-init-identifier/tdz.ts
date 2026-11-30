// Row FI-1: a top-level call before the declaration throws.
fetch('/t085-items', EARLY);
const EARLY = { method: 'PUT' };
