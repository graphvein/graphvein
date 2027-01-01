const pixel = 'data:image/gif;base64,R0lGODlhAQABAAAAACw=';

export const written = () => fetch('data:text/plain,hello');
export const constant = () => fetch(pixel);
export const mime = (type: string, body: string) => fetch(`data:${type};base64,${body}`);
export const object = (id: string) => fetch('blob:' + id);
export const blank = () => fetch('about:blank');

// One of two addresses is a request.
export const either = (saved: boolean) => fetch(saved ? '/t212l' : pixel);
// A name that only starts like a scheme.
export const path = () => fetch('/data:x/t212l');
