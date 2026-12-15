import os

import requests

USER_HOST = os.getenv("USER_HOST", "user")
CART_URL = os.environ["CART_URL"]


def check(user_id):
    return requests.get(f"http://{USER_HOST}:8080/check/{user_id}")


def add(item):
    return requests.post(CART_URL + "/add/" + item)
