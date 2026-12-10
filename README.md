# SocialFlow — Distributed Microservices Social Media Platform

SocialFlow is a high-performance, event-driven social media backend built with **Go**, **gRPC**, **GraphQL**, **PostgreSQL**, and **Redis**. It is designed to scale horizontally to millions of active users with sub-millisecond in-memory caching, hybrid fanout feeds, and real-time WebSocket notifications.

---

## 📚 Core Architecture & Engineering Documentation

* 🚀 [**System Optimization, High-Scale Architecture & Testing Roadmap**](file:///c:/Users/Chetan/Documents/Developer/Projects/Social-Media/SYSTEM_OPTIMIZATION_SCALING_AND_TESTING_ROADMAP.md) — Comprehensive master guide covering what is left to build, scaling to millions of users, performance optimizations, database tuning, and the full test suite blueprint.
* 📰 [**Feed Service System Design**](file:///c:/Users/Chetan/Documents/Developer/Projects/Social-Media/feed-service/SYSTEM_DESIGN.md) — Timeline architecture, fanout-on-write vs fanout-on-read, celebrity thresholds, and Redis sorted set indexing.
* 🔔 [**Notification Service System Design**](file:///c:/Users/Chetan/Documents/Developer/Projects/Social-Media/notification-service/SYSTEM_DESIGN.md) — Multi-channel dispatch (In-App WebSockets, FCM/APNs, Email), smart aggregation ("like storms"), and unread badge synchronization.

---

## 🏗️ Architecture Overview

```
                                  ┌────────────────────────┐
                                  │      Client Apps       │
                                  │  (Web / iOS / Android) │
                                  └────┬──────────────┬────┘
                                       │              │
                   GraphQL / gRPC Read │              │ WebSocket (Port 8085)
                                       ▼              ▼
                          ┌─────────────────┐   ┌──────────────────────────────┐
                          │   API Gateway   │   │  Notification WS Gateway     │
                          │   (Port 8080)   │   │  (Persistent Conn Cluster)   │
                          └────────┬────────┘   └──────────────┬───────────────┘
                                   │ gRPC                      │ Redis Pub/Sub
        ┌──────────────────────────┼───────────────────────────┼──────────────────────────┐
        ▼                          ▼                           ▼                          ▼
┌───────────────┐          ┌───────────────┐           ┌───────────────┐          ┌───────────────┐
│ user-service  │          │ post-service  │           │follow-service │          │ feed-service  │
│ (Port 50051)  │          │ (Port 50052)  │           │ (Port 50053)  │          │ (Port 50054)  │
│  PostgreSQL   │          │  PostgreSQL   │           │  PostgreSQL   │          │Redis Timelines│
└───────────────┘          └───────┬───────┘           └───────┬───────┘          └───────▲───────┘
                                   │                           │                          │
                                   │ Domain Events (Outbox)    │ Domain Events (Outbox)   │
                                   ▼                           ▼                          │
                       ┌───────────────────────────────────────────┐                      │
                       │        Redis Streams (social:events)      ├──────────────────────┘
                       └─────────────────────┬─────────────────────┘
                                             │
                                             ▼
                               ┌───────────────────────────┐
                               │   notification-service    │
                               │   (Port 50055 & 8085)     │
                               │  PostgreSQL + Redis WS    │
                               └───────────────────────────┘

┌───────────────────────────┐    ┌──────────────────────────┐
│    moderation-service     │    │       chat-service        │
│     (Port 50056)          │    │     (Port 50057)          │
│ Blocks, mutes, reports    │    │  Messaging + presence     │
│       PostgreSQL          │    │  PostgreSQL + Redis       │
└──────────────────────────┘    └──────────────────────────┘
```

---

## 📦 Repository Structure

```
Social-Media/
├── backend/
│   ├── api-gateway/            # Public GraphQL gateway (:8080)
│   ├── user-service/           # Auth, profiles, and JWT (:50051)
│   ├── post-service/           # Posts, comments, likes, search (:50052)
│   ├── follow-service/         # Social graph & follow counts (:50053)
│   ├── feed-service/           # Hybrid fanout & Redis timelines (:50054)
│   ├── notification-service/   # Realtime WS (:8085) & push alerts (:50055)
│   ├── moderation-service/     # Block/mute graph & content safety (:50056)
│   ├── chat-service/           # Messaging, conversations, presence (:50057)
│   ├── platform/observability/ # Shared OpenTelemetry & metrics
│   ├── proto/                  # Shared Protocol Buffers & gRPC stubs
│   └── tests/                  # Integration and k6 load tests
├── frontend/                   # Next.js 15 App Router web client (:3000)
├── deploy/                     # Docker & deployment configs
├── nginx/                      # Nginx reverse proxy configurations
├── scripts/                    # Database seeding and smoke test scripts
├── dev.ps1                     # Dev orchestrator script (backend + frontend)
├── go.work                     # Go multi-module workspace
└── README.md
```

### Backend Microservices Directory

| Service | Directory | Port | Description | Primary Datastore |
| :--- | :--- | :--- | :--- | :--- |
| **`api-gateway`** | `backend/api-gateway` | `:8080` | Public GraphQL API gateway (gqlgen), auth middleware, dataloaders. | In-Memory Query Cache |
| **`user-service`** | `backend/user-service` | `:50051` | User registration, authentication, JWT tokens, profile management. | PostgreSQL |
| **`post-service`** | `backend/post-service` | `:50052` | Post creation, editing, deletion, archiving, media uploads, likes, threaded comments, full-text and hashtag search. | PostgreSQL (media bytes included) |
| **`follow-service`** | `backend/follow-service` | `:50053` | Social graph, follow/unfollow relationships, follower counts. | PostgreSQL |
| **`feed-service`** | `backend/feed-service` | `:50054` | Chronological activity streams, hybrid fanout, Redis timeline cache. | Redis (Sorted Sets) |
| **`notification-service`** | `backend/notification-service` | `:50055`, `:8085` | In-app real-time alerts, mobile push (APNs/FCM), email, roll-ups. | PostgreSQL + Redis Pub/Sub |
| **`moderation-service`** | `backend/moderation-service` | `:50056` | Block/mute graph, content reporting, reviewer queue. | PostgreSQL |
| **`chat-service`** | `backend/chat-service` | `:50057` | Direct and group messaging, read watermarks, presence and typing. | PostgreSQL + Redis |
| **`proto`** | `backend/proto` | N/A | Shared Protocol Buffer definitions and compiled gRPC code stubs. | N/A |

---

## 🌐 Live Deployment (Render free tier)

| Service | URL |
| --- | --- |
| App (Next.js frontend) | https://socialflow-web-pbdc.onrender.com |
| GraphQL gateway + playground | https://socialflow-probe.onrender.com/ |

Sign in with **chetan@example.com / password123**, or any of the six seeded
accounts (`priya@example.com`, `arjun@example.com`, `maya@example.com`,
`dev@example.com`, `sara@example.com` — same password).

Two free web services deploy from this repository:

- **Backend** (`Dockerfile`) — the seven gRPC services, the GraphQL gateway,
  schema migrations, and a loopback Redis on one 512 MB instance. The gateway
  owns the public port, so `/query`, `/stream`, and the playground are live.
- **Frontend** (`Dockerfile.web`) — the Next.js `standalone` server, reading
  `GATEWAY_URL` so its route handlers proxy to the gateway above.

Environment for the backend: `DATABASE_BASE_URL` (base URL only, no query
string; the entrypoint appends `/postgres` and each database name) plus
`DB_SSLMODE=require`, `JWT_SECRET` (the entrypoint derives `MYSECRETKEY` from
it so user-service signs what the gateway verifies), and `DB_MAX_CONNS=2` so
seven pools fit the connection budget. The entrypoint provisions the six
databases and re-runs migrations on every boot, which makes restarts and scale-
to-zero wake-ups safe. The frontend only needs `GATEWAY_URL`.

The live deployment runs on Neon Postgres, so it is not affected by the 30-day
expiry of Render's free database plan. The six databases (`socialflow_users`,
`socialflow_posts`, `socialflow_follows`, `socialflow_notifications`,
`socialflow_moderation`, `socialflow_chat`) live in one Neon project.

Free instances sleep after 15 minutes of inactivity, so the first request can
take about a minute. `scripts/seed.mjs` retries through the gateway's per-IP
auth rate limit, so it can populate a fresh deployment directly.

Post media is stored in Postgres rather than an object store: the composer
posts a file to the frontend's `/api/media` route, which forwards it to the
gateway's `POST /media`; post-service keeps the bytes in `post_media` and the
gateway serves them back at `/media/{id}`. That needs no third-party account
and survives a redeploy, because a container's disk does not. Uploads are
capped at 25 MB each, which is roughly forty before the free database's 1 GB
fills up.
## 🛠️ Local Development & Running Services

### Prerequisites
* Go 1.26+ installed
* PostgreSQL 16+ running on `localhost:5432`
* Redis 7+ running on `localhost:6379`
* [Air](https://github.com/air-verse/air) for live reloading

### Quickstart
1. **Clone the repository and inspect the workspace**:
   ```bash
   git clone https://github.com/chetansachan/socialflow.git
   cd socialflow
   ```
2. **Synchronize dependencies**:
   ```bash
   go work sync
   ```
3. **Start all services with live reload**:
   Using PowerShell:
   ```powershell
   ./dev.ps1
   ```
   Or using Foreman/Honcho with the included `Procfile`:
   ```bash
   foreman start
   ```
4. **Open GraphQL Playground**:
   Navigate to [http://localhost:8080/](http://localhost:8080/) in your browser.

### Frontend

```powershell
cd frontend
npm install
npm run dev
```

Open [http://localhost:3000](http://localhost:3000). The Next.js app talks to the
gateway through a same-origin proxy (`/api/graphql`), keeps both tokens in
httpOnly cookies, and refreshes the access token transparently. See
[`frontend/README.md`](frontend/README.md) for the route map, auth flow, and
design system.

### Demo data

With PostgreSQL, Redis, and the services up:

```powershell
node scripts/seed.mjs
```

This creates six accounts, follow edges, twelve posts (some with media), five
comments, likes, and a direct conversation. It is idempotent by account and by
post. Sign in with **chetan@example.com / password123**.

`node scripts/smoke.mjs` runs the API paths the frontend depends on and prints a
pass/fail line for each.


