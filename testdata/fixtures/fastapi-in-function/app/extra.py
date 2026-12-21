from fastapi import FastAPI


def add_extra(target: FastAPI) -> None:
    @target.post("/extra")
    def extra():
        return "extra"
