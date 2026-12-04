// Row FI-16 (T111): an HTTP client wrapper's init members read in its own file.
import { fetchCredentials, unknownCredentials, bogusCredentials, MODE } from './credentials';
function poll(url: string) { return fetch(url, { method: 'POST', credentials: fetchCredentials() }); }
export function viaPoll() { return poll('/t085-items'); }
function relay(url: string) { return poll(url); }
export function viaRelay() { return relay('/t085-items'); }
export function direct() { return fetch('/t085-items', { method: 'POST', credentials: fetchCredentials() }); }
function sendMode(url: string, o?: RequestInit) { return fetch(url, { method: 'POST', mode: MODE, ...o }); }
export function viaMode() { return sendMode('/t085-items'); }
function pollUnknown(url: string) { return fetch(url, { method: 'POST', credentials: unknownCredentials() }); }
export function viaPollUnknown() { return pollUnknown('/t085-items'); }
function pollBogus(url: string) { return fetch(url, { method: 'POST', credentials: bogusCredentials() }); }
export function viaPollBogus() { return pollBogus('/t085-items'); }
function pollParameter(url: string, c?: RequestCredentials) { return fetch(url, { method: 'POST', credentials: c ?? fetchCredentials() }); }
export function viaPollParameter() { return pollParameter('/t085-items', 'bogus' as RequestCredentials); }
