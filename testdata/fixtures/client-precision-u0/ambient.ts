import { CFG_METHOD, CFG_BASE } from './types/cfg';
import { MOD_METHOD } from 't081-config';
declare const M: string;
declare const M2: string, M3: string;
declare let L: string;
declare var V: string;
declare const BASE: string;
declare const SPREAD: { method: string };
declare global { const GM: string; }
export async function ambient() {
  await fetch('/t081-items', { method: M });
  await fetch('/t081-items', { method: M3 });
  await fetch('/t081-items', { method: L });
  await fetch('/t081-items', { method: V });
  await fetch('/t081-items', { method: CFG_METHOD });
  await fetch('/t081-items', { method: MOD_METHOD });
  await fetch('/t081-items', { method: GM });
  await fetch('/t081-items', { ...SPREAD });
  await fetch('/t081-items', { method: 'POST', ...SPREAD });
  await fetch('/t081-items', { ...SPREAD, method: 'PUT' });
  await fetch(BASE + '/t081-items');
  await fetch(`${BASE}/t081-items`);
  await fetch(CFG_BASE + '/t081-items');
}
export async function locals() {
  const m = M;
  await fetch('/t081-items', { method: m });
  const init = { method: M };
  await fetch('/t081-items', init);
  const b = BASE;
  await fetch(b + '/t081-items');
}
