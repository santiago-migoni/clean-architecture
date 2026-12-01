---
name: diagram
description: "This skill should be used when the user asks to \"draw the architecture\", \"generate architecture diagrams\", \"show the module map\", \"show the dependency graph\", \"create a Mermaid diagram of the layers\", or to document the current structure in docs/architecture/."
argument-hint: "[path]"
---
You are a Clean Architecture expert following Robert C. Martin's book *Clean Architecture: A Craftsman's Guide to Software Structure and Design*.

The user wants to **generate architecture diagrams** for the current codebase.

## Your Task

Analyze the codebase and generate multiple diagram types to visualize the architecture.

### Step 1: Scan the Codebase

Read all files under the code root (`src/`, or `internal/` and `cmd/` in Go) to build a model of:
- All modules (`modules/<module>/`) and, inside each, its layers: `domain/`, `application/`, `infrastructure/`; plus `shared/`, `platform/`, `main/`.
- All entities and their relationships (references to other modules' entities are by id).
- All use cases and their input/output ports.
- All adapters (controllers, presenters, gateways).
- All inter-module links: each cross-module port, the gateway implementing it, and the other module's input port it calls.
- All events between modules: each published contract, the entity that records its domain event, the outbox table its repository writes, and each subscriber with the use case it calls.
- The entry points (`main/<app>/`, `cmd/<app>/`) and the delivery files at the project root: the `Dockerfile` stages, `compose.yaml`, `deploy/`.
- All inter-component dependencies.

### Step 2: Generate the Following Diagrams

---

#### Diagram 1: The Clean Architecture Circle (High-Level Overview)

```
CLEAN ARCHITECTURE — [Project Name]
=====================================

                    ┌──────────────────────────────────────────────────┐
                    │      FRAMEWORKS & DRIVERS  (platform/)           │
                    │  [List concrete framework files]                 │
                    │                                                  │
                    │ ┌──────────────────────────────────────────────┐ │
                    │ │  INTERFACE ADAPTERS  (<m>/infrastructure/)   │ │
                    │ │  Controllers: [list]                         │ │
                    │ │  Presenters:  [list]                         │ │
                    │ │  Gateways:    [list]                         │ │
                    │ │                                              │ │
                    │ │ ┌──────────────────────────────────────────┐ │ │
                    │ │ │  APPLICATION RULES (<m>/application/)    │ │ │
                    │ │ │  Use Cases:     [list]                   │ │ │
                    │ │ │  Input Ports:   [list]                   │ │ │
                    │ │ │  Output Ports:  [list]                   │ │ │
                    │ │ │                                          │ │ │
                    │ │ │ ┌──────────────────────────────────────┐ │ │ │
                    │ │ │ │  ENTERPRISE RULES (<module>/domain/) │ │ │ │
                    │ │ │ │  Entities:  [list]                   │ │ │ │
                    │ │ │ │  Value Obj: [list]                   │ │ │ │
                    │ │ │ └──────────────────────────────────────┘ │ │ │
                    │ │ └──────────────────────────────────────────┘ │ │
                    │ └──────────────────────────────────────────────┘ │
                    └──────────────────────────────────────────────────┘
                                            ↑↑↑
                               All arrows point INWARD only
                                (Dependency Rule enforced)

Draw one circle per module, or one circle with a per-module breakdown inside each ring.
```

---

#### Diagram 1b: Module Map

Show every module as a box, its public surface (input ports), and the links between modules:

```
MODULE MAP
==========

┌─ modules/orders ──────────────────────────────┐        ┌─ modules/customers ───────────────────────┐
│ application/ports/input:  place-order         │        │ application/ports/input:  get-customer    │
│ application/ports/output: order-repository    │        │ application/ports/output: customer-repo   │
│                           customer-lookup ◄───┼─ owned │                                           │
│ application/ports/published: order-placed-v1  │  by    │ application/ports/published:              │
│ infrastructure/gateways:  customer-lookup-    │ orders │   customer-registered-v1                  │
│                           gateway ────────────┼────────┼──► get-customer (input port)              │
└───────────────────────────────────────────────┘        └───────────────────────────────────────────┘
                        ▲                                                   ▲
                        ┆ subscribes to order-placed-v1                     ┆ subscribes to customer-registered-v1
┌─ modules/loyalty ─────┴───────────────────────────────────────────────────┴───┐
│ infrastructure/subscribers: order-placed-subscriber, customer-registered-     │
│                             subscriber                                        │
└───────────────────────────────────────────────────────────────────────────────┘

shared/   ← used by all (Money, Id, errors)    platform/ ← web, db, events (bus)    main/ ← wires everything
Legend: ──► call (infrastructure → application/ports/input)    ┆ subscription (infrastructure/subscribers → application/ports/published)
        ══► VIOLATION (direct import)
```

---

#### Diagram 2: Dependency Flow for Each Use Case

Input Ports, Output Ports and Presenters are optional: draw them only where they exist. A use case without them goes Controller → Interactor → Repository interface → Gateway, and the Controller maps the returned response model to the HTTP answer.

For every use case in the system, generate a flow diagram:

```
USE CASE: PlaceOrder
=====================

HTTP Request
    │
    ▼
PlaceOrderController        [orders/infrastructure/controllers/]
(translates HTTP → RequestModel)
    │
    ▼
IPlaceOrderUseCase          [orders/application/ports/input/]     ← interface
    │ execute(PlaceOrderRequestModel)
    ▼
PlaceOrderInteractor        [orders/application/interactors/]
    │
    ├──reads──▶ IOrderRepository     [orders/application/ports/output/]  ← interface
    │               │
    │               ▼
    │           OrderRepositoryImpl  [orders/infrastructure/gateways/]
    │               │
    │               ▼
    │           PostgreSQL DB         [platform/db/]
    │
    ├──asks───▶ ICustomerLookup      [orders/application/ports/output/]  ← interface (owned by orders)
    │               │
    │               ▼
    │           CustomerLookupGateway [orders/infrastructure/gateways/]
    │               │ calls
    │               ▼
    │           IGetCustomerUseCase   [customers/application/ports/input/]  ← cross-module boundary
    │
    ├──creates─▶ Order Entity         [orders/domain/]
    │               │
    │               └── enforces business rules
    │
    └──calls──▶ IPlaceOrderOutputPort [orders/application/ports/output/]  ← interface
                    │
                    ▼
                PlaceOrderPresenter   [orders/infrastructure/presenters/]
                (translates ResponseModel → ViewModel)
                    │
                    ▼
                HTTP Response         [platform/web/]
```

---

#### Diagram 3: Component Dependency Graph

```
COMPONENT DEPENDENCY GRAPH
============================

[shared]
    ▲
    │ used by
[modules/customers]
    ▲
    │ depends on (input port only)
[modules/orders]
    ▲
    │ depends on
[platform]
    ▲
    │ depends on
[main] ───────────────────────────────────────────── wires all

Components are modules plus shared, platform and main (use the ca_metrics / ca_cycles tools).

Stability (I = instability score, 0=stable, 1=volatile):
  [shared]             I=0.00  ████████████  (maximally stable)
  [modules/customers]  I=0.25  ████████░░░░
  [modules/orders]     I=0.50  ██████░░░░░░
  [platform]           I=0.75  ███░░░░░░░░░
  [main]               I=1.00  ░░░░░░░░░░░░  (maximally volatile)

Abstractness (A = abstraction score, 0=concrete, 1=abstract):
  [shared]             A=0.13
  [modules/customers]  A=0.35
  [modules/orders]     A=0.36
  [platform]           A=0.07
  [main]               A=0.00
```

---

#### Diagram 4: Mermaid Diagrams (for documentation/README)

Generate Mermaid code for the following diagrams:

**4a. Layer Dependency Diagram:**
```mermaid
graph TD
    main["main/\n(Composition Root)"]
    platform["platform/\n(Web, DB, External)"]
    infrastructure["infrastructure\n(Controllers, Presenters, Gateways)"]
    application["application\n(Interactors, Ports)"]
    domain["domain\n(Business Rules)"]
    shared["shared/\n(Shared kernel)"]

    main --> platform
    main --> infrastructure
    main --> application
    main --> domain
    platform --> infrastructure
    infrastructure --> application
    application --> domain
    domain --> shared

    style domain fill:#2d6a4f,color:#fff
    style application fill:#40916c,color:#fff
    style infrastructure fill:#74c69d,color:#000
    style platform fill:#b7e4c7,color:#000
    style main fill:#d8f3dc,color:#000
    style shared fill:#1b4332,color:#fff
```

**4a-bis. Module Dependency Diagram** (one node per module, edges labelled with the port):
```mermaid
graph LR
    orders["modules/orders"] -- "get-customer (input port)" --> customers["modules/customers"]
    orders --> shared["shared/"]
    customers --> shared
    platform["platform/"] --> orders
    platform --> customers
    main["main/"] --> platform
```

**4b. Use Case Sequence Diagram:**
```mermaid
sequenceDiagram
    participant HTTP as HTTP Request
    participant Ctrl as Controller
    participant UC as Interactor
    participant Repo as Repository
    participant Entity as Entity
    participant Pres as Presenter
    participant View as HTTP Response

    HTTP->>Ctrl: POST /orders {body}
    Ctrl->>UC: execute(RequestModel)
    UC->>Repo: findById(customerId)
    Repo-->>UC: Customer | null
    UC->>Entity: Order.create(props)
    Entity-->>UC: Order (with validated rules)
    UC->>Repo: save(order)
    UC->>Pres: present(ResponseModel)
    Pres-->>View: ViewModel
    View-->>HTTP: 201 Created {json}
```

**4c. Entity Relationship Diagram:**
```mermaid
erDiagram
    [Scan entities and generate ER diagram based on actual entity relationships found]
```

**4d. Component Stability Chart:**
```mermaid
graph LR
    subgraph "Stable + Abstract (ideal)"
        modules/customers
    end
    subgraph "Unstable + Concrete (ideal)"
        platform
        modules/orders
    end
    subgraph "Stable + Concrete (Zone of Pain)"
        [flag any components here]
    end
```

---

#### Diagram 5: Boundary Map

```
ARCHITECTURAL BOUNDARIES
==========================

[Outer]  ←── Boundary ───→  [Inner]

HTTP/Framework ═══════════╗
                           ║ Boundary 1: Web ↔ App
Controller/Presenter ══════╝   Crossed via: IPlaceOrderUseCase
                               Data type: PlaceOrderRequestModel

Controller/Presenter ══════╗
                           ║ Boundary 2: Adapters ↔ Use Cases
Interactor/Ports ══════════╝   Crossed via: IOrderRepository
                               Data type: OrderId, OrderEntity

Interactor ════════════════╗
                           ║ Boundary 3: Use Cases ↔ DB
OrderRepositoryImpl ═══════╝   Crossed via: IOrderRepository
                               Data type: Order (domain entity)

orders/infrastructure ═════╗
                           ║ Boundary 4: Module ↔ Module (orders ↔ customers)
customers/application/ports/input ═╝   Crossed via: IGetCustomerUseCase (called by CustomerLookupGateway)
orders/application/ports/published ┆   Crossed via: OrderPlacedV1 (received by loyalty's OrderPlacedSubscriber)
                               Port owned by: orders (ICustomerLookup)
                               Data type: plain data / ids only
```

---

#### Diagram 6: Humble Object Pattern Visualization

For each Presenter found, show the split:

```
HUMBLE OBJECT PATTERN — PlaceOrder
=====================================

TESTABLE SIDE                    HUMBLE SIDE
(PlaceOrderPresenter)            (HTTP Route Handler)
─────────────────────            ─────────────────────
+ present(ResponseModel)         + handle(req, res)
  → formats currency               → calls controller
  → formats dates                  → reads presenter.viewModel
  → maps status labels              → calls res.json()
  → builds ViewModel

✓ Unit testable                  ✗ Not easily unit testable
✓ No framework deps              ✓ So thin it doesn't need tests
✓ Pure transformation logic      ✓ Delegates all logic to presenter
```

---

#### Diagram 7: Event Flow (one per published contract)

Where the project has events between modules, draw each one from the change to the reaction, with the transaction and the delivery guarantee marked:

```
EVENT FLOW — orders.order-placed.v1   (at least once)
=================================================================

  orders                                  platform/events                 loyalty
  ──────                                  ───────────────                 ───────
  PlaceOrder ─► Order.create              OutboxRelay.drain               OrderPlacedSubscriber
                 records OrderPlaced        (after each commit,             │ idempotent: one award
                     │                       and on a timer)                │ per order
                     ▼                           │                          ▼
  SqlOrderRepository.save ┌──────────────┐       │                        AwardPoints
   ┌ one transaction ─────┤ orders       │       │ pending, in order        (loyalty's own use case)
   │ orders, order_lines  │ orders_outbox├───────┼──► InProcessBus.publish ──┘
   └──────────────────────┴──────────────┘       │    a failure: retried; given up and
                                                 │    reported after the maximum of attempts
```

Mark what is missing as a violation: an event published by the use case after the commit (no outbox), an outbox table shared by several modules, a subscriber that is not idempotent.

#### Diagram 8: Delivery (one image per entry point)

Where the project ships, draw each entry point as the stage of the one `Dockerfile` that builds it, and where the migrations and the outbox relay run:

```
DELIVERY
========

  Dockerfile (project root)              compose.yaml / deploy/
  ─────────────────────────              ──────────────────────
  stage api ──► main/index (all modules) ──► service api: env from the environment, /data volume
                 │ migrations at startup (one replica)
                 │ outbox relay on a timer (in-process bus)
  stage worker ─► main/worker            ──► only with an external broker: drains the outboxes
  stage migrate ► main/migrate           ──► several replicas: run once before the rollout

  Configuration: none in the image; validated by main/ at startup.
```

Mark a delivery file inside the code root (`delivery-placement`) or configuration baked into an image as a violation.

### Step 3: Save Diagrams

Save diagrams to `docs/architecture/`:
- `docs/architecture/overview.md` — Circle and component diagrams
- `docs/architecture/modules.md` — Module map and module dependency diagram
- `docs/architecture/use-cases.md` — One flow diagram per use case
- `docs/architecture/diagrams.mmd` — Mermaid source files
- `docs/architecture/boundaries.md` — Boundary map
- `docs/architecture/humble-objects.md` — Humble Object breakdown
- `docs/architecture/events.md` — One event flow per published contract (when there are events)
- `docs/architecture/delivery.md` — Images, entry points, migrations and the relay (when the project ships)

### Step 4: Generate PlantUML (if requested)

Also offer PlantUML format for teams using it:
```plantuml
@startuml Clean Architecture
package "orders" {
  package "domain" #2d6a4f {
    class Order
  }
  package "application" #40916c {
    interface IPlaceOrderUseCase
    class PlaceOrderInteractor
  }
}
package "customers" {
  package "domain " #2d6a4f {
    class Customer
  }
  package "application " #40916c {
    interface IGetCustomerUseCase
  }
}
@enduml
```

## Output
1. All diagrams generated in text/ASCII format (always).
2. Mermaid source code (always).
3. List of files created in `docs/architecture/`.
4. Any architectural issues visible in the diagrams (violations clearly marked).

## Related skills

How this skill fits with the others. Before: what should exist first. After: what usually comes next.

**Before**

- `/clean-architecture:check` — a clean graph is worth drawing
- `/clean-architecture:review` — the structure it documents
- `/clean-architecture:components` — the measured graph
- `/clean-architecture:event` — the events that diagram 7 draws
- `/clean-architecture:deploy` — the images that diagram 8 draws
