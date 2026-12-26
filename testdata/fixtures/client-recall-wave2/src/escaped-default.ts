import axios from 'axios';

async function _get5(url: string) {
  const response = await axios.get(url);
  return response.data;
}

export default { get: _get5 };
