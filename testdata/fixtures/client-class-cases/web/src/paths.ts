import axios from 'axios';

// A method that is handed whole paths behind its own prefix.
class Pages {
  private pages = axios.create();
  open(path: string) { return this.pages.get(`/svc/${path}`); }
  orders(id: string) { return this.open(`orders/${id}`); }
}
export const pages = new Pages();
export const about = () => pages.open('about');
