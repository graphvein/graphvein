export const ITEMS = {
  BASE: '/api/items',
  BY_ID: (itemId: string) => `/api/items/${itemId}`,
  HISTORY: (itemId: string) => `/api/items/${itemId}/history`,
  ENTITY: (type: string, id: string) =>
    `/api/entities/${type}/${encodeURIComponent(id)}`,
} as const;

export const PASSED = { BASE: '/api/passed', BY_ID: (id: string) => `/api/passed/${id}` };
export const WRITTEN = { BY_ID: (id: string) => `/api/written/${id}` };
export const CONDITIONAL = { BY_ID: (id: string) => (id ? `/api/cond/${id}` : '/api/cond') };
export const WITH_METHOD = {
  byId(id: string) {
    return `/api/method/${id}`;
  },
  BY_ID: (id: string) => `/api/method/${id}`,
};
