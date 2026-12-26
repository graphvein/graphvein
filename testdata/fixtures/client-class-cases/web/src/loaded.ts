export class Loaded {
  constructor(private readonly root: string) {}
  list() { return fetch(`${this.root}/items`); }
}
export const direct = new Loaded('/api');
