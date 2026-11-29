# Deploy — TypeScript / JavaScript

The complete, tested version of this code is [`examples/typescript`](../../../examples/typescript): the same application in every language. CI builds its image and calls it.

Files: `Dockerfile`, `.dockerignore` and `compose.yaml` at the project root. The entry point is `src/main/server.ts`; the composition root it starts is `src/main/index.ts`.

## What the entry point needed

Nothing new. `server.ts` already reads `DB_PATH` and `PORT` through `loadConfig` (the only line that touches `process.env`), migrates through `createApp`, listens on every interface and drains the outboxes on a timer. The image runs it the way `npm start` does, with `tsx`: the migrations are `.sql` files read beside the code at startup, so the code is not bundled. `tsx` is therefore a runtime dependency:

```json
{
  "dependencies": {
    "express": "^5.3.0",
    "tsx": "^4.23.15"
  }
}
```

A project that compiles to JavaScript instead (`tsc` with `outDir`, or a bundler) copies the build output and its `.sql` files, and starts `node dist/main/server.js`; the rules do not change.

## Dockerfile

```dockerfile
# One image per entry point: each is a named final stage (`docker build --target api .`). All of them share the
# modules; the image starts the entry point and nothing else. Configuration is not baked in: the environment sets
# DB_PATH and PORT, and src/main/config.ts validates them at startup (a wrong value stops the container).

# Production dependencies only (express, and tsx, which runs the TypeScript the same way `npm start` does).
FROM node:22-slim AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev

# The api entry point (src/main/server.ts). Migrations run at startup (one replica, SQLite), and the outbox relay
# drains on a timer in this process: its subscribers live on the in-process bus, so a separate worker would not see them.
FROM node:22-slim AS api
ENV NODE_ENV=production
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY package.json ./
COPY src ./src
RUN mkdir /data && chown node:node /data
USER node
VOLUME /data
EXPOSE 3000
CMD ["node", "--import", "tsx", "src/main/server.ts"]
```

## .dockerignore

```text
# Only what the image runs: package files and src/. Never tests, docs, local data or secrets.
*
!package.json
!package-lock.json
!src/
src/**/*.test.ts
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
      PORT: "3000"
    ports:
      - "3000:3000"
    volumes:
      - shop-data:/data

volumes:
  shop-data:
```

## Build and run

```bash
docker build --target api -t shop-api .
docker run --rm -p 3000:3000 -e DB_PATH=/data/shop.db -v shop-data:/data shop-api
docker compose up --build
```

## A second entry point (not in the example)

A `worker` that only drains the outboxes into an external broker is `src/main/worker/index.ts` (and the api's entry point moves to `src/main/api/index.ts`). It gets its own final stage, with the same dependencies and code, and only its command differs:

```dockerfile
FROM api AS worker
CMD ["node", "--import", "tsx", "src/main/worker/index.ts"]
```

A `migrate` entry point (`src/main/migrate/index.ts`: open the connection, run every module's migrations, exit) gets a stage the same way, and runs once before the api starts.
