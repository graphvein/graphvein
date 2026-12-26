from fastapi import Depends, FastAPI

app = FastAPI(dependencies=[Depends(TokenGuard("{{P:py-guard}}"))])


@app.get("/g/py", dependencies=[Depends(require_token("{{P:py-guard-token}}")), Depends(HTTPBasicAuth("svc", "{{P:py-guard-basic}}"))])
def guarded():
    return {}
