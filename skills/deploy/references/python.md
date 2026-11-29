# Deploy — Python

The complete, tested version of this code is [`examples/python`](../../../examples/python): the same application in every language. CI builds its image and calls it.

Files: `Dockerfile`, `.dockerignore` and `compose.yaml` at the project root. The entry point is `src/shop/main/__main__.py` (`python -m shop.main`); the composition root it starts is `src/shop/main/app.py`.

## What the entry point needed

One change: uvicorn listens on every interface, as the other examples do. Bound to `127.0.0.1`, the server is unreachable from outside its container.

```python
import uvicorn
from fastapi import FastAPI


def serve(app: FastAPI, port: int) -> None:
    uvicorn.run(app, host="0.0.0.0", port=port)  # every interface: a container needs it
```

The migrations are package data (`[tool.setuptools.package-data] "*" = ["*.sql"]`), so the wheel carries them beside their gateways and the composition root finds them at startup.

## Dockerfile

```dockerfile
# One image per entry point: each is a named final stage (`docker build --target api .`). All of them share the
# modules; the image starts the entry point and nothing else. Configuration is not baked in: the environment sets
# DB_PATH and PORT, and shop/main/config.py validates them at startup (a wrong value stops the container).

# Build the wheel: the package and its migrations (package data), without the dev dependencies.
FROM python:3.11-slim AS build
WORKDIR /src
COPY pyproject.toml ./
COPY src ./src
RUN pip wheel --no-cache-dir --wheel-dir /wheels .

# The api entry point (python -m shop.main). Migrations run at startup (one replica, SQLite), and the outbox relay
# drains on a timer in this process: its subscribers live on the in-process bus, so a separate worker would not see them.
FROM python:3.11-slim AS api
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
COPY --from=build /wheels /wheels
RUN pip install --no-cache-dir /wheels/*.whl && rm -rf /wheels \
 && useradd --system --no-create-home app && mkdir /data && chown app /data
USER app
VOLUME /data
EXPOSE 8000
CMD ["python", "-m", "shop.main"]
```

## .dockerignore

```text
# Only what the image runs: pyproject.toml and src/. Never tests, docs, local data or secrets.
*
!pyproject.toml
!src/
**/__pycache__
**/*.egg-info
```

## compose.yaml

```yaml
# Local run of the api image: `docker compose up --build`. The configuration comes from here, not from the image.
services:
  api:
    build:
      context: .
      target: api
    environment:
      DB_PATH: /data/shop.db
      PORT: "8000"
    ports:
      - "8000:8000"
    volumes:
      - shop-data:/data

volumes:
  shop-data:
```

## Build and run

```bash
docker build --target api -t shop-api .
docker run --rm -p 8000:8000 -e DB_PATH=/data/shop.db -v shop-data:/data shop-api
docker compose up --build
```

## A second entry point (not in the example)

A `worker` that only drains the outboxes into an external broker is `src/shop/main/worker/__main__.py` (and the api's entry point moves to `src/shop/main/api/__main__.py`). It gets its own final stage, with the same installed package, and only its command differs:

```dockerfile
FROM api AS worker
CMD ["python", "-m", "shop.main.worker"]
```

A `migrate` entry point (`python -m shop.main.migrate`: open the connection, run every module's migrations, exit) gets a stage the same way, and runs once before the api starts.
