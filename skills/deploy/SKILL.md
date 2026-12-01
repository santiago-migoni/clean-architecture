---
name: deploy
description: "This skill should be used when the user asks to \"containerize the app\", \"write a Dockerfile\", \"add docker compose\", \"deploy the application\", \"add a Kubernetes manifest\", \"run the migrations in production\", \"add a worker for the outbox\", or asks where build and deployment files go in a Clean Architecture project (delivery is a detail, Clean Architecture Chapters 17 and 26)."
argument-hint: "[entry point, e.g. api or worker]"
---
You are a Clean Architecture expert following Robert C. Martin's book *Clean Architecture: A Craftsman's Guide to Software Structure and Design*.

The user wants to **package and deploy** the application: an image per entry point, a way to run it locally, and the manifests of an environment.

The optional argument names the entry point to package (`api`, `worker`, `migrate`). Without it, package every entry point the project has.

## Delivery is a detail

The database is a detail, the web is a detail, frameworks are details (Chapter 17). **How the application is built and deployed is one more**: the modules do not know whether they run in a container, a VM or a test. Build and deployment files are as far out as `platform/` and `main/`, so they live **outside the code**:

| File | Where | Contains |
|---|---|---|
| `Dockerfile` | project root | one named final stage per entry point (`api`, `worker`, `migrate`) |
| `.dockerignore` | project root | an allow-list: only what the images build or run (never tests, docs, local data, secrets) |
| `compose.yaml` | project root | running the images locally: the configuration, the ports, the volumes, a real database if there is one |
| `deploy/` | project root | the manifests of an environment (Kubernetes, Helm, Terraform), created when the first one exists |

Never inside the code root (`src/`, `internal/`, `src/<package>/`), and never inside a module: `ca_scan` and the hook report a `Dockerfile`, a `Containerfile`, a `compose.yaml`, a `kustomization.yaml` or a `Chart.yaml` found there (`delivery-placement`: HIGH inside a module, MEDIUM elsewhere in the code).

## The rules

1. **One image per entry point.** Each entry point (`main/<app>/`, `main/<app>/__main__.py`, `cmd/<app>/`) is a named final stage of the one `Dockerfile` (`docker build --target <app>`). Every image contains all the modules: the entry points share them, and a module is never deployed alone. Two modules that must be deployed apart are two applications, not two images of one.
2. **The image starts its entry point, and nothing else.** No script that wires objects, reads a configuration file or runs a second process: the composition root does the wiring, the entry point starts it.
3. **No configuration in the image.** No `.env` copied, no production value in an `ENV` line. The environment (compose, the orchestrator) sets the variables; `main/` reads them once at startup and validates them, so a wrong value stops the container before it serves anything (`config-placement` already keeps every other layer from reading the environment). Secrets come from the orchestrator's secret store, as variables or files the entry point reads.
4. **Small and safe.** A build stage with the toolchain and the dev dependencies; a final stage with only what runs, as a non-root user. Data lives in a volume (`/data`), never in the image's layers.
5. **The `.dockerignore` is an allow-list.** Start from `*` and allow back the package files and the code root: tests, docs and local databases never reach the build context.
6. **Migrations belong to the modules.** Each module owns its migrations; the runner lives in `platform/db/`; `main/` hands it every module's list. With **one replica** (and SQLite), the entry point migrates at startup. With **several replicas**, add a `migrate` entry point (`main/migrate/`, `cmd/migrate/`) that only runs them and exits, run once before the new version starts (a Kubernetes Job or init container; `depends_on: condition: service_completed_successfully` in compose), and stop migrating at the api's startup.
7. **The outbox relay runs where the subscribers are.** With an **in-process bus**, the relay drains in the process that holds the subscribers (the api, on a timer): a separate worker would publish to a bus nobody listens to. With an **external broker** (Kafka, SQS, NATS), add a `worker` entry point (`main/worker/`, `cmd/worker/`) that only drains the outboxes into the broker, with its own stage, and remove the timer from the api. No module changes either way: the relay is in `platform/events/` and the timer in the entry point.
8. **CI builds every image and runs it.** Build each stage, start it with its configuration, and call one route that touches the database (a `404` for an unknown id is enough). A wrong setting must stop it.

## Your Task

### Step 1: Find the entry points
List the entry points: `main/index` or `main/<app>/` (TypeScript), `main/__main__.py` or `main/<app>/__main__.py` (Python), `cmd/<app>/main.go` (Go). Each gets a stage. If the argument names one that does not exist yet (`worker`, `migrate`), create it first with the `main` skill: an entry point that reads the configuration, builds what it needs through the composition root and runs.

### Step 2: The Dockerfile
At the project root. A build stage (dependencies first, so they are cached; then the code), and one final stage per entry point: the runtime only, a non-root user, a writable `/data` declared as a volume, the port exposed, and the entry point as the command.

### Step 3: The `.dockerignore`
At the project root, as an allow-list of the package files and the code root; leave tests out.

### Step 4: `compose.yaml`
At the project root: one service per entry point, built with its `target`, with the configuration as `environment`, the port, and a named volume for `/data`. A real database, when the project has one, is a service here too.

### Step 5: Migrations and the relay
Decide rule 6 and rule 7 for the project and write the decision in `docs/architecture/` (an ADR): how many replicas, where the migrations run, where the relay runs.

### Step 6: Manifests (only when an environment exists)
In `deploy/<environment>/` or `deploy/k8s/`, `deploy/helm/`: the image of each entry point, its variables and secrets, the volume or the database, and the `migrate` job before the rollout.

### Step 7: CI
Build each stage and run it as in rule 8.

**Before writing the files, read the reference for the project's language.** Each one has the example's Dockerfile, `.dockerignore` and `compose.yaml`, what the entry point needed, and how a second entry point is added:

- [TypeScript / JavaScript](references/typescript.md)
- [Python](references/python.md)
- [Go](references/go.md)

The complete, tested application is in `examples/<language>` of the plugin; CI builds each image and calls it (`scripts/smoke-image.sh`).

## Validation Checklist

- [ ] `Dockerfile`, `.dockerignore` and `compose.yaml` are at the project root, manifests in `deploy/`; nothing of the kind in the code (`delivery-placement` is clean).
- [ ] One named stage per entry point; every image contains all the modules and starts its entry point.
- [ ] No configuration or secret in the image; a wrong setting stops the container at startup.
- [ ] The final stage has no toolchain or dev dependency and runs as a non-root user; data is in a volume.
- [ ] The `.dockerignore` is an allow-list without tests, docs or local data.
- [ ] Migrations stay with their modules; with several replicas they run once, in a `migrate` entry point, before the rollout.
- [ ] The outbox relay runs in the process that holds the subscribers, or in a `worker` when the bus is external.
- [ ] CI builds every image and calls it.

## Output
1. The files created, at the project root and in `deploy/`.
2. The entry points and their stages.
3. Where the migrations and the outbox relay run, and why.
4. The commands to build and run each image.

## Related skills

How this skill fits with the others. Before: what should exist first. After: what usually comes next.

**Before**

- `/clean-architecture:main` — the entry points it packages
- `/clean-architecture:test` — a green suite before an image is built
- `/clean-architecture:init` — the project root where the files live

**After**

- `/clean-architecture:check` — `delivery-placement`
- `/clean-architecture:event` — a worker for the relay when the bus is an external broker
- `/clean-architecture:migrate` — a project that keeps delivery files inside the code
- `/clean-architecture:diagram` — draw the delivery view (diagram 8)
