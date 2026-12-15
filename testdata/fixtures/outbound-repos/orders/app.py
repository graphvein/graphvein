import os

import requests
from fastapi import FastAPI

app = FastAPI()

USERS = os.environ["USERS_URL"]


@app.get("/health")
def health():
    return {}


def profile(uid):
    # PL-L8 across members: USERS_URL is set by the project-level Compose
    # file, whose service users is built from the member users.
    return requests.get(f"{USERS}/users/{uid}")


def me():
    # PL-L8 across members: a literal host naming the project-level
    # Compose service users.
    return requests.get("http://users:8000/users/me")


def missing():
    # Placed on users, but no route of users matches (PL-R8).
    return requests.get("http://users:8000/nothing/here")


def legacy():
    # The service legacy is built from a folder that is no project member:
    # unplaced (PL-R14).
    return requests.get("http://legacy:9000/old")


def own():
    # The base names the caller's own member: its own index decides
    # (PL-R14, never linked across).
    return requests.get(os.environ["ORDERS_SELF_URL"] + "/health")
