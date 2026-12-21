import axios from "axios";

export const listOrders = () => axios.get("http://shop.test/orders");
