FROM python:3.14-slim
WORKDIR /srv
COPY . /srv
RUN pip install --no-cache-dir fastapi uvicorn
# K3: exec form, WORKDIR /srv mapped back to cmd/svc by the COPY line.
CMD ["uvicorn", "--factory", "cmdapp.main:create_docker", "--host", "0.0.0.0"]
