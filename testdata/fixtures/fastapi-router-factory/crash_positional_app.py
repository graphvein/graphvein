from fastapi import FastAPI

# FastAPI.__init__ is keyword-only: a positional argument raises TypeError
# at import, so this is no app (T092 Revision 1).
crash_positional_app_app = FastAPI(True)


@crash_positional_app_app.get("/positional-app")
def positional_app():
    return {}
