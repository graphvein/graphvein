from shop.server import shop_server


@shop_server.tool()
def find_order(number: int) -> str:
    return str(number)


@shop_server.tool
def cancel_order(number: int) -> str:
    return str(number)
