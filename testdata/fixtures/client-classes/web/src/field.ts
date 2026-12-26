import axios, { type AxiosInstance } from 'axios';

// A client held in a field that only the constructor writes.
export class Direct {
  private own: AxiosInstance;
  constructor() {
    this.own = axios.create({ baseURL: '/api' });
  }
  list() { return this.own.get('/items'); }
  one(id: string) { return this.own.get(`/items/${id}`); }
}

// A client the constructor is given at the one place that makes the object.
export class Given {
  constructor(protected readonly client: AxiosInstance) {}
  all = () => this.client.get('/api/items');
  remove = (id: string) => this.client.delete(`/api/items/${id}`);
}
class Api extends Given {
  constructor() {
    const scoped = axios.create();
    super(scoped);
  }
}
export const given = new Api();

// Two objects with clients of their own.
export class Two {
  constructor(private readonly target: AxiosInstance) {}
  list() { return this.target.get('/items'); }
}
export const first = new Two(axios.create({ baseURL: '/api' }));
export const second = new Two(axios.create({ baseURL: '/v2' }));

// A client another method replaces.
export class Replaced {
  private http = axios.create({ baseURL: '/api' });
  use(next: AxiosInstance) { this.http = next; }
  list() { return this.http.get('/items'); }
}

export const direct = new Direct();
export const replaced = new Replaced();
