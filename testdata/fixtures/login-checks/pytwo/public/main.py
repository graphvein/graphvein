from fastapi import FastAPI

app = FastAPI()


@app.get("/none/public")
def public():
    return {}
