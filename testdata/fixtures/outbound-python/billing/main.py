from fastapi import FastAPI

app = FastAPI()


@app.post("/invoices")
def create_invoice():
    return {}


@app.get("/health")
def health():
    return {}
