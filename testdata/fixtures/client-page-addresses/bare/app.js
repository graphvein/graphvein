export const bare = (id, part) => fetch(`api/items/${id}/parts/${part}`);
export const bareBelow = (id) => fetch(`docker/${id}/info`);
