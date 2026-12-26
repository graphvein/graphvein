import type { Command } from "commander";

export function registerOrders(program: Command) {
  const orders = program.command("orders").description("Orders");
  orders.command("list").action(() => {});
  orders.command("add").action(() => {});
}
