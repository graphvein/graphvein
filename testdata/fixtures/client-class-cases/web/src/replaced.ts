// A method that a class below declares again: `this` may be that class.
class Items {
  load(url: string) { return fetch(url); }
  all() { return this.load('/items'); }
}
class ApiItems extends Items {
  load(url: string) { return fetch(`/api${url}`); }
}
export const replacedLoad = () => new ApiItems().all();
const through = (items: Items) => items.load('/items');
export const replacedGiven = () => through(new ApiItems());
// The class is known exactly.
export const exactLoad = () => new Items().load('/api/items');

// A class that only has a method of the same name changes nothing.
class Orders {
  fetchAll(url: string) { return fetch(url); }
  all() { return this.fetchAll('/api/items'); }
}
export class Reports {
  fetchAll(url: string) { return fetch(`/v2${url}`); }
}
export const unrelated = () => new Orders().all();

// A class that a function extends (a mixin).
class Lists {
  read(url: string) { return fetch(url); }
  all() { return this.read('/items'); }
}
const prefixed = (Base: typeof Lists) => class extends Base {
  read(url: string) { return fetch(`/api${url}`); }
};
const ApiLists = prefixed(Lists);
export const mixedIn = () => new ApiLists().all();
