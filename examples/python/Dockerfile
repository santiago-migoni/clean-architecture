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
