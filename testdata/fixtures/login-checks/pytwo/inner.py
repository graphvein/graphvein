from fastapi import FastAPI

inner = FastAPI()


@inner.get("/seen/inner")
def below():
    return {}
