import os

import httpx
import requests
from fastapi import FastAPI, Query
from pydantic_settings import BaseSettings
from sqlalchemy import create_engine
from sqlmodel import Field, SQLModel

API_TOKEN = "{{P:py-const-token}}"
PLAIN = "{{R:py-const-plain}}"
BASE = "https://svc:{{P:py-const-base}}@api.example.net"


class Settings(BaseSettings):
    api_url: str = "https://svc:{{P:py-settings-url}}@api.example.net"
    db_password: str = "{{P:py-settings-password}}"
    prefix: str = "/api"


settings = Settings()
app = FastAPI(root_path="/v1", servers=[{"url": "https://svc:{{P:fastapi-server}}@h.example.net"}], description="See https://svc:{{P:fastapi-description}}@h.example.net")
engine = create_engine("postgresql://svc:{{P:sqlalchemy-url}}@db:5432/app")
engine2 = create_engine("mysql://db/app", connect_args={"password": "{{P:sqlalchemy-argument}}"})


class User(SQLModel, table=True):
    id: int = Field(primary_key=True)
    password: str = Field(default="{{P:sqlmodel-secret-column}}")
    callback: str = Field(default="https://svc:{{P:sqlmodel-default}}@h.example.net")


@app.get("/hooks/{{K:fastapi-path}}")
def hook(token: str = "{{P:fastapi-query-default}}", key: str = Query("{{P:fastapi-query-call}}", description="like https://svc:{{P:fastapi-query-text}}@h.example.net")):
    """Reads https://svc:{{P:py-docstring}}@h.example.net."""
    requests.get("https://svc:{{P:py-requests-user}}@api.example.net/api/items?page=1&token={{P:py-requests-query}}")
    requests.get("https://api.example.net/api/items", params={"token": "{{P:py-params}}"}, auth=("svc", "{{P:py-auth}}"))
    requests.get("https://api.example.net/hooks/{{R:py-path-token}}/run", headers={"Authorization": "Bearer {{R:py-header}}"})
    requests.get(f"{BASE}/api/items?access_token={API_TOKEN}")
    requests.get(BASE + "/api/items?q=" + PLAIN)
    requests.get("https://svc:" + "{{P:py-concat-split}}" + "@api.example.net/api/split")
    requests.get("https://svc:%s@api.example.net/api/fmt" % "{{P:py-percent}}")
    requests.get("https://svc:{}@api.example.net/api/fmt".format("{{P:py-format}}"))
    requests.get(os.getenv("ORDERS_URL", "https://svc:{{P:py-env-default}}@orders:8000") + "/orders")
    requests.get(os.environ.get("ORDERS_TOKEN", "{{P:py-env-secret-default}}"))
    requests.get(settings.api_url + "/api/settings")
    return {"ok": True}


client = httpx.AsyncClient(base_url="https://svc:{{P:httpx-base}}@api.example.net/v2?token={{P:httpx-base-query}}")


async def pull(secret: str = "{{P:py-param-default}}"):
    await client.get("/items?sig={{P:httpx-query}}")
    await client.request("https://svc:{{P:py-method-text}}@h.example.net", "/x")
