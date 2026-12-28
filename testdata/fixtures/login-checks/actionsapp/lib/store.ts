export const orders: { id: number; owner: string; note: string }[] = [];

export const store = {
  async findOrders(owner?: string) {
    return orders.filter((o) => owner === undefined || o.owner === owner);
  },
  async createOrder(owner: string, note: string) {
    orders.push({ id: orders.length + 1, owner, note });
    return orders.length;
  },
};
