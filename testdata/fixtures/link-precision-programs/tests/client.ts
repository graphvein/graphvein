// Nothing says which program these calls reach.
export const start = () => fetch('/gm-other/start');
export const root = () => fetch('/', { method: 'POST' });
