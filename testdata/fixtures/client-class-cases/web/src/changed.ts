import axios from 'axios';

// Options that other code gets before they are read.
const given = { baseURL: '/api' };
class Changing {
  private changing;
  constructor(config: { baseURL: string }) {
    config.baseURL = '/v2';
    this.changing = axios.create(config);
  }
  list() { return this.changing.get('/items'); }
}
const changing = new Changing(given);
export const changedItems = () => changing.list();

const tweaked = { baseURL: '/api' };
const tweak = (config: { baseURL: string }) => { config.baseURL = '/v2'; };
tweak(tweaked);
const fromTweaked = axios.create(tweaked);
export const tweakedItems = () => fromTweaked.get('/items');
