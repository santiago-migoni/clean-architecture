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
