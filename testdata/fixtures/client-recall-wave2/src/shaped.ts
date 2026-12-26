import axios from 'axios';

export async function _get2(url: string) {
  const response = await axios.get(url);
  return response.data;
}
const extra = { ping: () => 1 };
const makeGetter = () => _get2;
const notFn = makeGetter();
let mutableGet = _get2;

export const spreadObj = { ...extra, get: _get2 };
export const namedObj = { get: _get2 };
export { notFn, mutableGet };
