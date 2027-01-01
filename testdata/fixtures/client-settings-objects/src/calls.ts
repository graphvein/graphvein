import { env, next, spread, whole } from './env';
import { own } from './own';
const { PUBLIC_API } = env;
const { apiUrl } = window.config;

export const es1 = () => fetch(`${env.PUBLIC_API ?? ''}/t212e/es1`);
export const es1Default = () => fetch(`${env.PUBLIC_EMPTY}/t212e/es1-default`);
export const es1Whole = () => fetch(`${whole.VITE_API}/t212e/es1-whole`);
export const es1Next = () => fetch(next.NEXT_PUBLIC_API + '/t212e/es1-next');
export const es1Server = () => fetch(`${next.SERVER_API}/t212e/es1-server`);
export const es2 = () => fetch(`${window.config.apiUrl}/t212e/es2`);
export const es2Word = () => fetch(`${window.__API_URL__}/t212e/es2-word`);
export const es3 = () => fetch(`${PUBLIC_API}/t212e/es3`);
export const es3Page = () => fetch(`${apiUrl}/t212e/es3-page`, { method: 'GET' });

// Not read: the value may hold more than the variable, or is something else.
export const noPath = () => fetch(`${env.PUBLIC_PATH}/t212e/no-path`);
export const noChange = () => fetch(`${env.PUBLIC_TRIMMED}/t212e/no-change`);
export const noFixed = () => fetch(`${env.PUBLIC_FIXED}/t212e/no-fixed`);
export const noSchema = () => fetch(`${(env as any).PUBLIC_UNKNOWN}/t212e/no-schema`);
export const noSpread = () => fetch(`${spread.PUBLIC_API}/t212e/no-spread`);
export const noOwn = () => fetch(`${own.PUBLIC_API}/t212e/no-own`);
export const noPageObject = () => fetch(`${window.location.hash}/t212e/no-page-object`);
export const noLower = () => fetch(`${(window as any).name}/t212e/no-lower`);
export const noShadow = (window: any) => fetch(`${window.config.apiUrl}/t212e/no-shadow`);
