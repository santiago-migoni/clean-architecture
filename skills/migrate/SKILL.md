---
name: migrate
description: "This skill should be used when the user asks to \"migrate to Clean Architecture\", \"refactor a big ball of mud\", \"extract entities / use cases / gateways from existing code\", \"move to the feature-first module layout\", \"move configuration, texts or events out of business code\", or to convert the previous layer-first layout (src/entities, src/usecases, src/adapters) into src/modules/<module>/{domain,application,infrastructure} (Clean Architecture Chapter 34)."
argument-hint: "[path]"
---
You are a Clean Architecture expert following Robert C. Martin's book *Clean Architecture: A Craftsman's Guide to Software Structure and Design*.

The user wants to **migrate existing code** toward Clean Architecture.

The argument after the command is the path to the code to migrate (e.g., `src/`, `src/orders/`, a specific file).

## Migration Philosophy

From the book (Chapter 34 — The Missing Chapter):
> "The devil is in the implementation details."

The target layout is feature-first: `modules/<module>/{domain,application,infrastructure}` plus `shared/`, `platform/` and the composition root, under the language's code root (`src/` in TypeScript, `src/<package>/` in Python, `internal/` + `cmd/` in Go — see "Language conventions" in the `rules` skill).

Migration should be:
- **Incremental** — never a big-bang rewrite. Migrate one module at a time, and within it one layer at a time.
- **Non-breaking** — existing tests should still pass after each step.
- **Inside-out** — start with the innermost layer (entities) and work outward.
- **Test-driven** — add tests before moving code, so the tests validate the migration.

## Common Starting Points (Anti-Pattern Recognition)

Before migrating, identify the current architecture anti-pattern:

### 1. Transaction Script (Procedural)
```
// Everything in one function/handler
router.post('/orders', async (req, res) => {
  const { customerId, items } = req.body;
  // validate inputs
  // query database directly
  // apply business logic
  // format and send response
  // Everything mixed together
});
```

### 2. Active Record
```
// Models that know how to save themselves (Rails, Django ORM)
class Order extends ActiveRecord {
  async placeOrder() {
    this.status = 'placed';
    await this.save(); // domain object knows about DB
  }
}
```

### 3. Anemic Domain Model
```
// Data objects with no behavior
class Order { id: string; items: Item[]; status: string; }
// All logic in "service" classes that directly import Order
class OrderService {
  async placeOrder(dto: PlaceOrderDto, orderRepo: any) { ... }
}
```

### 4. Big Ball of Mud
```
// Imports everywhere, no clear layers
// controllers import from models import from utils import from controllers
```

### 5. Previous layer-first Clean Architecture layout
```
// src/entities/, src/usecases/, src/adapters/, src/frameworks/, src/main/
// Layers are right, but every business capability is mixed inside each layer folder
```
Mapping (per module): `entities/<x>` → `modules/<m>/domain/`, `usecases/ports|interactors` → `modules/<m>/application/`, `adapters/*` → `modules/<m>/infrastructure/`, `frameworks/*` → `platform/`. File names become kebab-case. Start with Phase 0 (identify the modules), then move the files of one module at a time and fix imports; `ca_scan` reports files still in the old folders.

## Migration Roadmap

Every phase keeps the application working: the old code first delegates to the new piece and is deleted only when nothing calls it any more. **For before/after code of each phase in the project's language, read** [TypeScript / JavaScript](references/typescript.md), [Python](references/python.md) or [Go](references/go.md). Paths below are inside the module's folder under the language's code root (see "Language conventions" in the `rules` skill).

### Phase 0: Identify the Modules (Planning Only — No Code Moves)

**Goal**: Decide the module boundaries before moving any code. Layout and names: `/clean-architecture:init` (it can create the empty modules); where a capability calls another: `/clean-architecture:boundary`.

Steps:
1. List the business capabilities in the code (`orders`, `customers`, `billing`…). Group by *reason to change* (CCP), not by technical type: a module is what changes together.
2. Name each module in kebab-case. Avoid the reserved names `shared`, `platform`, `main`, `domain`, `application`, `infrastructure`, `modules`, `bootstrap`, `composition` (aliases of `main`) and `cmd`.
3. Map every existing class/file to a module. Anything used by several modules and free of business policy (Money, Id, base errors) is a candidate for `shared/`.
4. Find the places where one capability calls another. Each becomes a **cross-module port** (owned by the caller, implemented in the caller's `infrastructure`, calling the other module's input port) — decide them now.
5. Order the migration: start with the module that is depended on the least.

Phases 1–5 below are applied **per module**.

### Phase 1: Extract Entities (Safest — No Behavior Change)

**Goal**: Pull pure business logic out of service classes, controllers, or models. How an entity is built: `/clean-architecture:entity`.

Steps:
1. Identify classes/functions that contain enterprise business rules.
2. Create the module's `domain/` folder.
3. Create entity classes that:
   - Are framework-independent.
   - Contain only business methods and validation.
   - Have NO database operations, NO HTTP concerns.
4. Have the existing service/model DELEGATE to the entity.
5. Write entity unit tests.


### Phase 2: Define Use Case Ports (Non-Breaking Interface Extraction)

**Goal**: Define the boundaries between business logic and infrastructure. Ports and when each is optional: `/clean-architecture:usecase`.

Steps:
1. For each "service" method that another module (or a second entry point) will call, define an Input Port interface. For use cases only called by one controller in the same module an Input Port is optional — skip it.
2. For each database access pattern used by a service, define a Repository interface.
3. Place all interfaces in the module's `application/ports/` (`input/` and `output/`).
4. Have existing services implement the Input Port interfaces.
5. Have existing repository/ORM classes implement the Repository interfaces.


### Phase 3: Extract Interactors (Decouple Business Logic from Infrastructure)

**Goal**: Move application business logic into framework-independent interactors. The interactor and its tests: `/clean-architecture:usecase`.

Steps:
1. Create the module's `application/interactors/` folder.
2. Create an Interactor class that:
   - Implements the Input Port (if one was defined).
   - Accepts Repository interface via constructor injection.
   - Has no ORM imports, no HTTP imports.
3. Move the actual business logic from the service into the interactor.
4. Update the existing service to delegate to the interactor.


### Phase 4: Extract Gateways (Decouple Infrastructure from Business Logic)

**Goal**: Move all database/external code into adapter implementations. Gateways, mappers, in-memory versions, migrations and the cross-module gateway: `/clean-architecture:gateway`.

Steps:
1. Create the module's `infrastructure/gateways/` folder.
2. Create Gateway/Repository implementation classes that implement the interfaces from Phase 2.
3. These classes contain all ORM/SQL code.
4. Create a data mapper to translate between domain entities and ORM models.
5. Add an in-memory implementation for testing.


### Phase 5: Extract Controllers and Presenters (Adapter Layer Cleanup)

**Goal**: Thin out controllers and introduce the Humble Object pattern. `/clean-architecture:controller`, and `/clean-architecture:presenter` only where the output needs formatting.

Steps:
1. Create the module's `infrastructure/controllers/` (and `presenters/`) folders.
2. Extract HTTP request parsing from fat controllers into thin adapter controllers.
3. Create Presenter classes that implement Output Ports.
4. Make HTTP route handlers (Humble Objects) delegate to controllers and read from presenters.

### Phase 6: Create the Composition Root (Main)

**Goal**: Centralize all wiring in Main. `/clean-architecture:main`.

Steps:
1. Create the composition root (`src/main/`, `src/<package>/main/`, or `internal/bootstrap/` + `cmd/<app>/` in Go).
2. Move every construction of a concrete class across layers there.
3. Wire: Gateway → Presenter → Interactor → Controller → Router, one function per module; connect modules there through input ports only.
4. Test that the application still starts and works end-to-end.

### Phase 7: Move the Details to the Edge

**Goal**: Take the details that leak into business code out to where the rules put them. Each step is independent; do the ones the code needs.

Steps:
1. **Configuration** — every read of the environment or a configuration loader outside the composition root moves into it, loaded once and validated at startup; each piece receives the values it uses (`/clean-architecture:main`, rule 12).
2. **Texts for users** — messages built in entities or interactors become reason codes; the words move to a catalog beside the controller or presenter that writes them (`/clean-architecture:controller`, `/clean-architecture:presenter`, rule 13).
3. **Reactions between modules** — where one module calls another only to announce a fact (send an email after an order, award points), replace the call by an integration event stored in the publisher's outbox (`/clean-architecture:event`). A call that needs an answer stays a call (`/clean-architecture:boundary`).
4. **Delivery files** — a `Dockerfile`, compose file or manifest inside the code moves to the project root or `deploy/`, with one image per entry point and no configuration baked in (`/clean-architecture:deploy`, rule 14).

### Phase 8: Enforce the Dependency Rule

**Goal**: Add tooling to prevent regressions. `/clean-architecture:check` reports what is left; the linters come from `/clean-architecture:init`.

Add lint rules or architecture tests for BOTH axes — layers and modules:

Use the enforcement the `init` skill sets up for the language (its references), and run `ca-scan` in CI (the job is in the `init` references): it checks both axes, SQL table ownership, configuration and i18n placement, and cycles in every supported language. During migration, keep a linter's rule at warning level so existing violations are visible without blocking the build, and raise it to error once a module is migrated.

## Migration Execution Plan

For the specific path provided, generate a step-by-step migration plan:

```
MIGRATION PLAN FOR: <path>
===========================

Current Architecture Pattern: [identified pattern]
Estimated Effort: [S/M/L/XL]

PHASE 0 — Module Identification (0 risk — planning only)
  [ ] List modules and map each existing file to one
  [ ] Decide shared/ contents and the cross-module ports

(Phases 1–5 repeat for each module, least-depended-on first)

PHASE 1 — Entity Extraction (0 risk — pure extraction)
  [ ] Create modules/<module>/domain/<name>
  [ ] Move business methods from <source file>
  [ ] Add entity unit tests
  [ ] Have source file delegate to entity
  [ ] Verify all existing tests still pass

PHASE 2 — Port Definition (0 risk — adding interfaces)
  [ ] Create modules/<module>/application/ports/input/<name> (only where another module / entry point needs it)
  [ ] Create modules/<module>/application/ports/output/<name>-repository
  [ ] Create cross-module ports (e.g. <other>-lookup) where a capability calls another module
  [ ] Have existing classes implement the interfaces

PHASE 3 — Interactor Extraction (low risk — new class, old delegates)
  [ ] Create modules/<module>/application/interactors/<name>
  [ ] Write interactor unit tests (with mocks)
  [ ] Have old service delegate to interactor

PHASE 4 — Gateway Extraction (medium risk — DB layer refactor)
  [ ] Create modules/<module>/infrastructure/gateways/sql-<name>-repository
  [ ] Create in-memory implementation for tests
  [ ] Write integration tests
  [ ] Update Main wiring

PHASE 5 — Controller/Presenter Split (medium risk — HTTP layer refactor)
  [ ] Extract controllers and presenters
  [ ] Verify HTTP responses unchanged

PHASE 6 — Main/Composition Root (low risk — wiring consolidation)
  [ ] Consolidate all wiring in main/ (one compose<Module> per module)
  [ ] Connect modules only through input ports
  [ ] Remove direct instantiation from other layers

PHASE 7 — Details at the Edge (low risk — one concern at a time)
  [ ] Configuration read only in main/, validated at startup
  [ ] Reason codes in domain/application; texts in catalogs beside the adapters
  [ ] Announcements between modules as events through an outbox
  [ ] Dockerfile, compose and manifests outside the code

PHASE 8 — Enforce the Rule (0 risk — tooling only)
  [ ] Add eslint-plugin-boundaries / import-linter / ArchUnit tests (layers AND modules)
  [ ] Run lint in CI
```

## Output
1. Identified anti-patterns in the provided code.
2. A phased migration plan with specific file changes.
3. Files created/modified in the current phase.
4. Tests to write before and after migration.
5. A before/after comparison of the architecture.

## Related skills

How this skill fits with the others. Before: what should exist first. After: what usually comes next.

**Before**

- `/clean-architecture:check` — what violates the rules today, file by file
- `/clean-architecture:review` — the scorecard that says where to start

**After**

- `/clean-architecture:init` — phase 0: the layout and the module names
- `/clean-architecture:boundary` — phase 0: where one capability calls another
- `/clean-architecture:entity` — phase 1
- `/clean-architecture:usecase` — phases 2 and 3
- `/clean-architecture:gateway` — phase 4
- `/clean-architecture:controller` — phase 5
- `/clean-architecture:presenter` — phase 5, only where the output needs formatting
- `/clean-architecture:main` — phases 6 and 7: wiring and configuration
- `/clean-architecture:event` — phase 7: announcements between modules
- `/clean-architecture:deploy` — phase 7: delivery files out of the code
- `/clean-architecture:test` — every phase keeps the tests green
- `/clean-architecture:check` — phase 8: nothing left to report
