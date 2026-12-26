import axios from 'axios';

async function _get3(url: string) {
  const response = await axios.get(url);
  return response.data;
}

export default {
  get: _get3,
  post(url: string) {
    return axios.post(url);
  },
};
