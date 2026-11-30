from fastapi import FastAPI

from factories import Host, create_workflow_router

# A test harness includes the factory directly, without /api/v2.
test_app = FastAPI()
test_app.include_router(create_workflow_router(Host(), guard=False, auto_register_job_routes=False))
