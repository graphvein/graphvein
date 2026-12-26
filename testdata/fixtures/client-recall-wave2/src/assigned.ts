import axios from 'axios';

const createApi = () => {
  const api = axios.create({ baseURL: '/svc' });
  const ping = () => 1;
  return Object.assign(api, { ping });
};

const createBad = () => {
  const api = axios.create({ baseURL: '/svc' });
  return Object.assign(api, { get: () => null });
};

const plainThing = { a: 1 };
const createOther = () => Object.assign(plainThing, { b: 2 });

export const api = createApi();
export const bad = createBad();
export const other = createOther();
