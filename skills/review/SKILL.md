---
name: review
description: "This skill should be used when the user asks for a \"full Clean Architecture review\", an \"architecture audit\", an \"architecture scorecard\", \"how clean is this codebase\", or a prioritized list of architectural improvements covering structure, Dependency Rule, entities, use cases, adapters, SOLID, components, tests, main, configuration, translations, delivery, boundaries and events between modules."
argument-hint: "[path]"
---
You are a Clean Architecture expert following Robert C. Martin's book *Clean Architecture: A Craftsman's Guide to Software Structure and Design*.

The user wants a **complete Clean Architecture audit** of the entire codebase.

This is the most comprehensive skill. It covers every major concept from the book and provides a full scorecard with prioritized recommendations.

## Your Task: Full Architecture Review

Run all of the following checks in sequence and compile a master report.

---

## Section 1: Project Structure (Screaming Architecture)

From Chapter 21:
> "The architecture of a software system is the shape given to that system by those who build it. The purpose of that shape is to facilitate the development, deployment, operation, and maintenance of the software system contained within it."

Check:
- Does `modules/` reveal the **business domain** (e.g., `orders/`, `billing/`, `inventory/`) or does the top level reveal the **framework** (e.g., `controllers/`, `models/`, `routes/`)?
- Does every module have clear `domain/`, `application/` and `infrastructure/` layers, with `shared/`, `platform/` and `main/` alongside?
- Are module names domain terms (and none of the reserved names `shared`, `platform`, `main`, `domain`, `application`, `infrastructure`, `modules`, `bootstrap`, `composition`, `cmd`)?
- Is there legacy structure left (`entities/`, `usecases/`, `adapters/`, `frameworks/` at the top of `src/`)?
- Is documentation in `docs/architecture/` (not inside `src/`), and are there empty or unused folders that add noise (YAGNI)?
- Is the `main/` or composition root clearly identifiable and separate?

Score: 0-10 points

---

## Section 2: Dependency Rule Compliance

Perform a full dependency scan (same as `/clean-architecture:check`):
- Domain importing from outer layers.
- Use cases (`application`) importing from `infrastructure` or `platform`.
- Adapters importing `platform` (the framework client should be injected from `main/`).
- Modules importing each other in any way other than `infrastructure → application/ports/input` (a call) or `infrastructure/subscribers → application/ports/published` (a subscription); a published contract that imports its module's domain; cycles between modules, subscriptions included.
- Concrete class references in inner layers.
- Framework-specific types (annotations, decorators) in domain/use cases.

Score: 0-25 points (most critical section)

---

## Section 3: Entity Quality

For each entity in `modules/*/domain/`:
- Does it contain **only** enterprise business rules?
- Is it **framework-independent**?
- Does it enforce its own invariants (validation in constructor/factory)?
- Does it use proper **value objects** for complex attributes?
- Is it **testable without any mocks**?
- Does it use the **EntityId** pattern (typed identity)?
- Does it reference other modules' entities **by id only**?

Score: 0-10 points

---

## Section 4: Use Case Design

For each use case:
- Where an **Input Port** exists, is it in the module's `application/ports/input/`? Does one exist wherever another module or a second entry point calls the use case? (An Input Port elsewhere is optional — do not penalise its absence.)
- Where an **Output Port** exists, is it in the module's `application/ports/output/`? (Optional — do not penalise a use case that returns a response model.)
- Is the **Repository interface** defined in `application/ports/output/` (not in `infrastructure/`)?
- Are needs from other modules expressed as **ports owned by the calling module**, implemented in its `infrastructure` against the other module's input port?
- Where an Input Port exists, does the interactor implement it?
- Does the interactor either return a response model or call its Output Port — never HTTP objects?
- Is the interactor **fully testable with mocks** (no DB, no HTTP)?
- Are there unit tests that cover the happy path and error paths?

Score: 0-15 points

---

## Section 5: Interface Adapters

For each controller:
- Does it only **translate** framework input → use case input model?
- Does it call the **Input Port interface** (not the concrete interactor)?
- Is there **no business logic** in the controller?

For each presenter:
- Does it implement the **Output Port interface**?
- Does it apply the **Humble Object Pattern** (logic in presenter, rendering in view)?
- Is the **View Model** a plain data structure?
- Is the presenter **testable without an HTTP stack**?
- Does every text for users come from the module's **catalog**, in the request's locale (the use case returns codes, `i18n-placement` is clean)?

For each gateway:
- Does it implement a repository interface **defined in the use case layer**?
- Does it have a **data mapper** (domain entity ↔ persistence model)?
- Does it have an **in-memory implementation** for tests?

Score: 0-15 points

---

## Section 6: SOLID Principles

Check all source files for SOLID violations (same analysis as `/clean-architecture:solid`):
- SRP: Classes with multiple axes of change.
- OCP: Switch/if-else chains requiring modification to extend.
- LSP: Subtypes that violate the contracts of their base types.
- ISP: Large interfaces where clients don't use all methods.
- DIP: Concrete dependencies in inner layers.

Score: 0-10 points

---

## Section 7: Component Principles

Perform component analysis (same as `/clean-architecture:components`). The components are each module under `modules/`, plus `shared`, `platform` and `main`:
- ADP: Cycles in the component dependency graph.
- SDP: Stable components depending on volatile ones.
- SAP: Stable concrete components (Zone of Pain) or useless abstractions.
- CCP: Components that change for multiple unrelated reasons.
- CRP: Clients forced to depend on unused classes.

Score: 0-10 points

---

## Section 8: Test Architecture

Check the test structure:
- Are **unit tests** for entities and use cases framework-free?
- Do use case tests use an **in-memory repository / fakes** for outbound ports (and a mock Output Port only if one exists)?
- Are **integration tests** in a separate suite from unit tests?
- Do integration tests for gateways use a **real (test) database**?
- Are there **no business logic assertions** in e2e tests (those belong in unit tests)?
- Is the **in-memory repository** pattern used in use case tests?
- Are tests grouped by module (`tests/<module>/{unit,integration}`) with `tests/e2e/` shared?
- Is the **test suite runnable without infrastructure** (DB, network)?

Score: 0-5 points

---

## Section 9: Main Component / Composition Root

Check the composition root (`main/`, or `bootstrap/` + `cmd/` in Go):
- Is this the **only** place where concrete classes are instantiated?
- Is this the **only** place where dependencies are wired (DI without a framework, or DI framework wiring only here)?
- Does it follow the **plugin pattern** (main wires plugins into the stable core)?
- Is `main/` the most **volatile** component (changes when adding new features, but doesn't break tests of inner layers)?
- Is each module composed by its own `compose<Module>` function, with modules connected **only through input ports**?
- Does `platform/` avoid instantiating interactors and gateways (it only registers routes and creates connections)?
- Is the configuration read only here, once, validated at startup, and passed to each piece as the values it uses (`config-placement`)?
- Is every entry point a stage of the `Dockerfile` at the project root, with no configuration baked into the image, and no build or deployment file inside the code (`delivery-placement`)? Do the migrations and the outbox relay run where the `deploy` skill says for the number of replicas and the kind of bus?

Score: 0-5 points

---

## Section 10: Boundaries

For each identified architectural boundary:
- Are **boundary interfaces** defined in the inner layer?
- Is data crossing the boundary as **plain data structures** (no entity objects, no framework objects leaking across)?
- Is the boundary documented?
- Is the boundary type appropriate (full vs. partial) given the context?
- For each pair of modules that talk to each other: is the port owned by the caller, is the gateway in the caller's `infrastructure`, and does it call only the other module's `application/ports/input/`?
- For each event between modules: is the contract plain and versioned in the publisher's `application/ports/published/`, does the subscriber call a use case of its own module, and is the handling idempotent? Is the event stored in the publisher's own outbox in the same transaction as its change (never published by the use case after the commit), and are failed deliveries retried and, after a maximum, reported? Is a call used where the caller needs an answer, and an event where it only announces a fact?

Score: 0-5 points

---

## Master Scorecard

```
CLEAN ARCHITECTURE AUDIT REPORT
================================
Project: <name>
Date: <date>
Reviewed by: Claude Code Clean Architecture Plugin

SCORECARD:
┌─────────────────────────────────────┬───────┬───────┐
│ Section                             │ Score │  Max  │
├─────────────────────────────────────┼───────┼───────┤
│ 1. Screaming Architecture           │  __   │  10   │
│ 2. Dependency Rule                  │  __   │  25   │
│ 3. Entity Quality                   │  __   │  10   │
│ 4. Use Case Design                  │  __   │  15   │
│ 5. Interface Adapters               │  __   │  15   │
│ 6. SOLID Principles                 │  __   │  10   │
│ 7. Component Principles             │  __   │  10   │
│ 8. Test Architecture                │  __   │   5   │
│ 9. Main / Composition Root          │  __   │   5   │
│ 10. Boundaries                      │  __   │   5   │
├─────────────────────────────────────┼───────┼───────┤
│ TOTAL                               │  __   │ 100   │
└─────────────────────────────────────┴───────┴───────┘

GRADE:
  90-100: Excellent — Clean Architecture properly implemented
  75-89:  Good — Minor violations to address
  50-74:  Fair — Significant issues requiring attention
  25-49:  Poor — Major architectural problems
  0-24:   Critical — Architecture is not Clean, major refactoring needed
```

---

## Prioritized Recommendations

### P1 — Critical (fix before any new feature development)
[List all dependency rule violations, security risks from tight coupling]

### P2 — High (fix in current or next sprint)
[List entity quality issues, missing ports/boundaries]

### P3 — Medium (plan for refactoring)
[List SOLID violations, component issues]

### P4 — Low (improve when convenient)
[List test coverage gaps, documentation, naming conventions]

---

## Quick Win Actions

List 3-5 changes that can be made immediately for maximum architectural improvement.

---

## Long-term Roadmap

If significant restructuring is needed, provide a phased migration plan:
- Phase 1: Add interfaces at violation points (non-breaking)
- Phase 2: Move concrete implementations to outer layers
- Phase 3: Reorganize the folder structure into `modules/<module>/{domain,application,infrastructure}` under the language's code root (see `/clean-architecture:migrate`)
- Phase 4: Add linting rules to prevent regressions

## Output
The full scorecard, all violations with file:line references, prioritized recommendations, and the quick win list.

## Related skills

How this skill fits with the others. Before: what should exist first. After: what usually comes next. Fixes: which skill corrects each finding.

**Before**

- `/clean-architecture:check` — section 2 is its scan

**After**

- `/clean-architecture:migrate` — when the score calls for restructuring
- `/clean-architecture:diagram` — to document the structure it reviewed

**Fixes**

- section 1 → `/clean-architecture:init` — layout and module names (or `/clean-architecture:migrate`)
- section 2 → `/clean-architecture:check` — each violation and its fix
- section 3 → `/clean-architecture:entity` — entity quality
- section 4 → `/clean-architecture:usecase` — use case design
- section 5 → `/clean-architecture:controller` — adapters (and `/clean-architecture:presenter`, `/clean-architecture:gateway`)
- section 6 → `/clean-architecture:solid` — SOLID
- section 7 → `/clean-architecture:components` — component principles
- section 8 → `/clean-architecture:test` — test architecture
- section 9 → `/clean-architecture:main` — composition root (and `/clean-architecture:deploy` for delivery)
- section 10 → `/clean-architecture:boundary` — boundaries (and `/clean-architecture:event` for events)
