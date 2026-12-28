import { API_ROOT } from './root';
export const fetchPage = async (input: string) => (await fetch(`${API_ROOT}${input}`)).json();
