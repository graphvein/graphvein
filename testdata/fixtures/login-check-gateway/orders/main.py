from fastapi import FastAPI

app = FastAPI()


@app.get("/none/checked/list")
def checked_list():
    return []


@app.get("/none/same/list")
def same_list():
    return []


@app.get("/none/basic/list")
def basic_list():
    return []


@app.get("/none/open/list")
def open_list():
    return []


@app.get("/none/key/list")
def key_list():
    return []


@app.get("/none/profile/list")
def profile_list():
    return []


@app.get("/none/page/list")
def page_list():
    return []


@app.get("/none/any/list")
def any_list():
    return []


@app.get("/none/lost/list")
def lost_list():
    return []


@app.get("/none/inside/list")
def inside_list():
    return []
