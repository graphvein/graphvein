import os
from urllib.parse import urljoin

import httpx
import requests

BILLING = os.environ["BILLING_URL"]
API = os.environ["API_URL"]
PLAIN = os.environ["PLAIN_URL"]
GATEWAY = os.environ["GATEWAY_URL"]
client = httpx.Client(base_url=os.environ["API_URL"])


def fstring():
    requests.post(f"{BILLING}/charge")


def concatenated():
    requests.post(BILLING + "/charge")


def formatted():
    requests.post("{}/refund".format(API))


def plain():
    requests.post(f"{PLAIN}/charge")


def joined():
    requests.post(urljoin(API, "/charge"))


def base_url():
    client.post("/refund")


def through_gateway():
    requests.post(f"{GATEWAY}/charge")
