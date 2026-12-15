import os
import urllib.request
from urllib.parse import urljoin

import aiohttp
import httpx
import requests
import urllib3
import uvicorn
from fastapi import FastAPI

from orders.settings import settings

app = FastAPI()

CATALOG = os.environ.get("CATALOG_URL")
BILLING = os.getenv("BILLING_URL", "http://billing:9000")
SESSION = requests.Session()
CLIENT = httpx.Client(base_url=os.environ["CATALOG_URL"])
LITERAL_CLIENT = httpx.Client(base_url="http://catalog:8000/api")
REBOUND = requests.Session()
REBOUND = requests.Session()


@app.get("/orders/{order_id}")
def get_order(order_id: int):
    return {}


def literal_host():
    # OB-PY1, OB-A1, SI-1: a Compose service named by a literal host.
    requests.get("http://catalog:8000/items")


def literal_template(item_id):
    # OB-A3: a literal origin and a parameter in the path.
    requests.get(f"http://catalog:8000/items/{item_id}")


def env_base(item_id):
    # OB-A4, OB-E1, SI-2: the base from Compose `environment`.
    requests.get(f"{CATALOG}/items/{item_id}")


def httpx_module():
    # OB-PY3: an httpx module function.
    httpx.get("http://catalog:8000/items")


def env_default():
    # OB-E1 with a default, SI-2: Compose sets the value.
    requests.post(BILLING + "/invoices")


def request_method():
    # requests.request with a literal method.
    requests.request("POST", f"{os.environ['CATALOG_URL']}/reserve")


def composed(item_id):
    # OB-A5: the host from the environment, a literal port.
    host = os.getenv("CATALOG_HOST", "catalog")
    requests.get("http://{h}:8000/api/items/{i}".format(h=host, i=item_id))


def percent():
    # OB-A3 through printf formatting.
    requests.get("http://catalog:8000/items/%s" % ("x",))


def session_module():
    # OB-PY2: a module-level session.
    SESSION.get("http://catalog:8000/health")


def session_with():
    # OB-PY2: a session bound by with.
    with requests.Session() as s:
        s.get("http://billing:9000/health")


class Billing:
    def __init__(self):
        self.session = requests.Session()

    def invoice(self):
        # OB-PY2: a session bound in __init__.
        return self.session.post("http://billing:9000/invoices")


def rebound():
    # A session bound twice: OB-U.
    REBOUND.get("http://catalog:8000/health")


def httpx_env_client():
    # OB-PY4, OB-A2: httpx joins the base path and the request path.
    CLIENT.get("/stock")


def httpx_literal_client():
    # OB-PY4 with a literal base: absolute and relative request URLs.
    LITERAL_CLIENT.get("stock")
    LITERAL_CLIENT.get("http://billing:9000/health")


async def async_client():
    # OB-PY4: httpx.AsyncClient bound by async with.
    async with httpx.AsyncClient(base_url="http://catalog:8000") as c:
        await c.get("/items")


async def in_process():
    # An in-process test client (an ASGI transport) is no outbound call.
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as tc:
        await tc.get("/orders/1")


async def aiohttp_calls():
    # OB-PY5: an absolute URL on a session without a base; a base_url
    # whose join depends on aiohttp's version (unresolved).
    async with aiohttp.ClientSession() as s:
        await s.get("http://catalog:8000/health")
    async with aiohttp.ClientSession(base_url="http://catalog:8000") as t:
        await t.get("/items")


def urllib_calls():
    # OB-PY6: urlopen with a URL and with a Request.
    urllib.request.urlopen("http://catalog:8000/items")
    urllib.request.urlopen(urllib.request.Request("http://billing:9000/invoices", data=b"{}"))
    req = urllib.request.Request("http://catalog:8000/api/reserve", method="POST")
    urllib.request.urlopen(req)


def joined():
    # OB-A8: urljoin of a literal base and of an environment base.
    requests.get(urljoin("http://catalog:8000/api/", "stock"))
    requests.get(urljoin(os.environ["CATALOG_URL"], "/health"))


def or_default():
    # OB-E2: `or` with a literal default; Compose sets nothing, so the
    # default names the service (SI-3).
    base = os.getenv("UNSET_CATALOG") or "http://catalog:8000"
    requests.get(base + "/items")


def branches(kind):
    # OB-A9: the URL is bound in both arms of an if: one of two targets.
    if kind == "stock":
        url = "http://catalog:8000/api/stock"
    else:
        url = "http://billing:9000/health"
    requests.get(url)


def external():
    # SI-E1 and SI-E2: a literal public host, and an environment value
    # naming one.
    requests.get("https://api.github.com/repos")
    requests.post(os.environ["PAYMENTS_URL"] + "/charges")


def planted():
    # A code default with credentials (SEC-2): never stored or shown.
    requests.get(os.getenv("TOKEN_URL", "https://svc:planted-pass-9183@catalog:8000") + "/items")


def placeholder():
    # A placeholder host (RFC 2606) outside documentation.
    requests.get("https://api.example.com/v1/things")


def local_calls():
    # SI-14: localhost on the container's own port; another port.
    requests.get("http://localhost:8000/orders/1")
    requests.get("http://127.0.0.1:9999/metrics")


def other_base():
    # OB-A7: a configuration object; OB-A6: a parameter.
    requests.get(f"{settings.API_URL}/items")


def parameter(url):
    requests.get(url)


def unread_library():
    # OB-PY9: a library Graphvein does not read: unplaced, for the Help
    # kind.
    urllib3.PoolManager().request("GET", "http://catalog:8000/items")


def unknown_host():
    # A host that names no service: unplaced, with the one route whose
    # path matches as the suggested target.
    requests.get("http://inventory:8000/api/reserve")


def webhook():
    # A webhook URL carrying its token in the path (planted, synthetic):
    # the token segment is stored as {redacted}; the host stays.
    requests.post("https://hooks.chat-relay.net/services/T0PLANT01/B0PLANT02/q8Zr4LmT2vXw9KpN3sYc7HdE")


if __name__ == "__main__":
    uvicorn.run(app, host="0.0.0.0", port=8000)
