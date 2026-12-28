import os

import httpx

ORDERS_URL = os.environ["ORDERS_URL"]


def nightly():
    return httpx.get(f"{ORDERS_URL}/none/orders").json()


if __name__ == "__main__":
    nightly()
