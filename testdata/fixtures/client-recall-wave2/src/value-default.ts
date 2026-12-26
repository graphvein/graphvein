import axios from 'axios';

async function _get4(url: string) {
  const response = await axios.get(url);
  return response.data;
}
const pick = () => _get4;
const chosen = pick();

export default { get: chosen };
