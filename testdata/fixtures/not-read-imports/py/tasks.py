from celery import Celery
from google.cloud import storage

app = Celery("tasks")
bucket = storage.Client()
