[简体中文](README.md) | English

# Aster AI Helpdesk

Aster AI Helpdesk is a self-hosted AI customer support platform with built-in human collaboration. It closes the loop from knowledge operations to ticketed handoff through a configurable service profile, reviewed knowledge, answer verification, and a human fallback path. It is not a thin wrapper around a general-purpose chatbot.

The project is industry-neutral: branding, assistant identity, welcome messages, quick questions, intents, and knowledge categories are configured in the admin console. A default generic profile and a small starter FAQ set are included; deployers still need to configure their own profile and publish their own knowledge before using it for real support. Typical uses include internal IT/HR help desks, property maintenance, public-service inquiries, education, and SaaS customer support.

> Stack: **Go + React/TypeScript + PostgreSQL + Qdrant + Redis + Docker Compose**, MIT License. See [VERSION](VERSION) and [CHANGELOG.md](CHANGELOG.md) for the current release.

**Good fit:** teams that need private deployment, answers grounded in approved FAQs or source documents, human handoff for low-confidence or out-of-scope questions, and permissions, audit logging, multiple workspaces, or open integration points.

**Not a good fit if you expect:** a zero-configuration industry knowledge pack, open-ended general conversation, autonomous execution of business actions, or built-in PDF/Word parsing, OCR, and vendor-specific IM SDKs.

## Quick start (local acceptance)

Prerequisites: Docker 24+ with Docker Compose v2 and a free port `8088`. Go and Node.js are not required just to try the product. Run the commands below from the repository root.

### 1. Create a local-acceptance `.env`

The following configuration is **for local acceptance only**: it uses the deterministic offline demo engine, plain HTTP cookies, and sample administrator credentials. `.env` is ignored by `.gitignore`; never reuse these sample values in production. If a `.env` already exists in the repository root, do not overwrite it—merge the local-acceptance values into it instead.

Bash / Git Bash / WSL:

```bash
cat > .env <<'EOF'
# Local acceptance only — do not use in production
APP_ENV=development
APP_PORT=8088
CORS_ORIGINS=http://localhost:8088,http://127.0.0.1:8088
COOKIE_SECURE=false
POSTGRES_PASSWORD=aster-local-db-password
DATABASE_URL=postgres://aster:aster-local-db-password@postgres:5432/aster?sslmode=disable
JWT_SECRET=local-only-jwt-secret-not-for-production-0123456789
ADMIN_NAME=Local Admin
ADMIN_EMAIL=admin@aster.local
ADMIN_PASSWORD=Admin@12345
LLM_PROVIDER=demo
EMBEDDING_PROVIDER=local
EMBEDDING_DIM=384
SEED_DEMO_DATA=false
EOF
```

Windows PowerShell:

```powershell
@'
# Local acceptance only — do not use in production
APP_ENV=development
APP_PORT=8088
CORS_ORIGINS=http://localhost:8088,http://127.0.0.1:8088
COOKIE_SECURE=false
POSTGRES_PASSWORD=aster-local-db-password
DATABASE_URL=postgres://aster:aster-local-db-password@postgres:5432/aster?sslmode=disable
JWT_SECRET=local-only-jwt-secret-not-for-production-0123456789
ADMIN_NAME=Local Admin
ADMIN_EMAIL=admin@aster.local
ADMIN_PASSWORD=Admin@12345
LLM_PROVIDER=demo
EMBEDDING_PROVIDER=local
EMBEDDING_DIM=384
SEED_DEMO_DATA=false
'@ | Set-Content -Path .env -Encoding ascii
```

### 2. Start the stack and check health

```bash
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:8088/api/health
```

The first build downloads images and compiles the services, so it takes a few minutes depending on your network.

### 3. Open the app

| Entry point | URL | Notes |
| --- | --- | --- |
| Customer app | <http://localhost:8088> | Register or sign in, ask questions, view conversations, hand off to a person, and rate answers |
| Admin console | <http://localhost:8088/admin> | Local sample administrator: `admin@aster.local` / `Admin@12345` |
| Health check | <http://localhost:8088/api/health> | PostgreSQL / Redis / Qdrant / FAQ sync status |

On first start the API applies database migrations, creates the administrator, and seeds a generic default service profile plus a few starter FAQs. Those FAQs only demonstrate the workflow; replace them with your own knowledge before real use.

To stop the stack, run `docker compose down` (keeps volumes). `docker compose down -v` also deletes the local data volumes and should only be used in a disposable environment.

### Local acceptance versus production

[.env.example](.env.example) is a **production-oriented** template (`APP_ENV=production`, secure cookies, a real model, and placeholders for strong secrets). Copying it unchanged will be rejected by production configuration checks or lack real model settings, so it is not the local-acceptance configuration above. The differences are deliberate:

| Setting | Local acceptance (`.env` above) | Production ([docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)) |
| --- | --- | --- |
| `APP_ENV` | `development` | `production` |
| `LLM_PROVIDER` | `demo`: deterministic offline engine, no model calls | `openai`: a real OpenAI-compatible model and API key |
| `COOKIE_SECURE` / entry point | `false` / HTTP `localhost` | `true` / HTTPS only, with exact `CORS_ORIGINS` |
| Database, JWT, and admin credentials | Fixed samples for this machine only | Strong random secrets and a real administrator email, kept private |
| Internal ports | Only `web` is published on 8088 by default | Do not expose PostgreSQL/Redis/Qdrant/API; do not use the dev override |
| Data and backups | Disposable local volumes | Follow the [deployment guide](docs/DEPLOYMENT.md) for backups, restore drills, upgrades, and hardening |

### Use a real model

To use a real model during local acceptance, change `LLM_PROVIDER` in `.env` to `openai` and point it at any OpenAI-compatible `/chat/completions` service:

```env
LLM_PROVIDER=openai
LLM_BASE_URL=https://api.deepseek.com/v1
LLM_API_KEY=sk-your-real-key
LLM_MODEL=deepseek-chat
```

The default embedding provider is the built-in `local` hashing embedder (384 dimensions). You can switch to OpenAI-compatible embeddings if needed. See section 4 of [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) for configuration, timeouts, dimension checks, fallback behavior, and index rebuilds. After editing `.env`, run `docker compose up -d api` so the API container is recreated with the new environment, and confirm the startup log no longer reports the demo engine.

## Core capabilities

| Capability | What it provides |
| --- | --- |
| Service profile and taxonomy | Configure branding, assistant identity, welcome text, quick questions, business scope, intents and knowledge categories, and supplemental guidance in the admin console. Each save creates an immutable version with rollback, without rebuilding images |
| Grounded knowledge Q&A | Published FAQs and source-document chunks enter hybrid retrieval (Qdrant dense vectors + BM25 lexical matching). Answers must cite knowledge actually supplied for that request; missing or invalid citations, low confidence, or out-of-scope questions trigger handoff. SSE streaming is supported |
| Knowledge operations | CSV/JSON batch import (up to 500 rows), draft/publish/rollback versions, source URLs and expiry dates; text/Markdown/static web-page ingestion with chunk preview, conflict hints, and review before publishing; retrieval evaluation and an end-to-end RAG regression set |
| Human collaboration and SLA | Ticket queue, claim, agent replies, close and rating; teams, members, assignment, default first-response/resolution SLAs, and overdue flags; `sla.breached` webhooks are enqueued at most once per ticket stage |
| Permissions, workspaces, and audit | Five roles (`owner / admin / supervisor / agent / analyst`) with action-level permissions, revocable sessions, and admin write auditing; multi-workspace isolation with PostgreSQL RLS and a non-superuser application role |
| External integrations | Website widget with isolated visitor sessions and an origin allowlist, scoped server API keys, signed webhooks, a generic signed inbound channel protocol (`email/im/webhook` gateway) with optional signed agent-reply callbacks. No vendor-specific enterprise IM SDK or protocol is built in |
| Customer data rights | Asynchronous export of the customer's own data (24-hour artifact, 10-minute download token), conversation deletion, and password-confirmed account deletion; legal holds block deletion; the retention CLI is dry-run by default |
| Observability and operations | Request IDs, Prometheus metrics, per-message token/estimated-cost/stage timings, admin analytics and usage views, satisfaction and intent analysis, sample alert rules, and a local notification drill |
| Engineering | Unit tests, integration E2E suites against real PostgreSQL/Redis/Qdrant, Docker Compose, CI, Dependabot, security policy, and architecture documentation |

## How it works

```text
Customer / website visitor / external channel
        │
        ▼
Nginx + React SPA ──► Go API ──► conversation orchestration
                                  (profile → intent → hybrid retrieval → model → citation check)
                                  ├─► published FAQs / source chunks: PostgreSQL is source of truth, Qdrant is the vector index
                                  ├─► untrusted, low-confidence, or out-of-scope ──► human ticket (SLA, webhooks)
                                  ├─► Redis: cache / rate limits / distributed locks / cross-instance SSE fan-out
                                  └─► external integrations / audit log / Prometheus metrics
```

A message first passes session ownership checks and rate limiting, then loads recent context, classifies intent using the active service profile, retrieves published knowledge with hybrid search, and asks the model for an answer with citations. The server verifies that the citations match the retrieved results actually supplied; otherwise the conversation is handed to a human. While a human is handling the conversation, customer messages go to the ticket and the AI is not invoked. Customers must be signed in, or use a visitor session issued by the website widget.

## Known limitations and production notes

- **The demo engine is not a production model.** `LLM_PROVIDER=demo` (or `auto` without `LLM_API_KEY`) uses a deterministic offline engine intended for UI acceptance and fixed regression tests; its answers do not represent a real model. In production, configure a real model explicitly and check startup logs, health, and evaluation results.
- **A citation check is not a fact check.** The server verifies that an answer cites valid knowledge supplied for that request; it does not prove that the knowledge is correct or current. Maintain a review process and evaluate with your own desensitized questions and a real model. The bundled `evals/golden/general-support.json` is a maintained regression fixture, not real traffic or evidence of production quality.
- **Channels are a generic protocol, not ready-made vendor adapters.** Inbound messages and reply callbacks use a signed gateway protocol; actual email or enterprise IM connectivity requires your own external gateway. Attachments, rich media, cards, and delivery receipts are not supported.
- **Knowledge sources are limited.** Text, Markdown, and static web pages are supported; PDF/Word parsing, OCR, and JavaScript rendering are not. Conflict hints are lexical similarity signals, not semantic validation, and do not replace human review.
- **Multi-workspace support has boundaries.** Each user currently belongs to one workspace, and sign-in/registration accepts a workspace slug. There is no top-bar workspace switcher, cross-workspace membership UI, or tenant quotas yet. The application must use the non-superuser `aster_app` role for RLS to be effective; managed PostgreSQL environments that cannot create roles need a DBA to provision it in advance.
- **SLA notifications stop at the webhook outbox.** There is no automatic escalation, direct email/IM delivery, warning threshold, or admin outbox page. `sla.breached` is enqueued at most once per ticket stage; external delivery and retries are handled by the webhook outbox.
- **Online deletion does not erase every copy.** Customer exports are stored as PostgreSQL JSONB (not object storage or streaming chunks). Delivered webhooks, customer downloads, human-retained copies, and backups are outside online cascading deletion; production operators must handle backup retention and external copies under their privacy policy.
- **Token and cost figures are operational estimates.** Missing provider usage is recorded as zero, and cost calculated from configured prices is an estimate, not a financial ledger.
- **Production still requires the security work.** Use strong random secrets, a real administrator email, HTTPS, `COOKIE_SECURE=true`, exact `CORS_ORIGINS`, no published internal ports, and `SEED_DEMO_DATA=false`; complete a backup/restore drill and the hardening checklist. See [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) and [SECURITY.md](SECURITY.md).

## Documentation map

The detailed architecture, API, and deployment documents are currently written in Chinese; the two READMEs are kept in sync.

| Document | Contents |
| --- | --- |
| [docs/README.md](docs/README.md) | **Documentation hub**: current documents and archived historical records |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Module boundaries, backend/frontend dependency rules, where new features belong |
| [docs/API.md](docs/API.md) | HTTP/SSE endpoints, authentication, error format, and compatibility contract |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | Production configuration, model integration, HTTPS, backup/restore, upgrades, hardening, troubleshooting, and acceptance checklist |
| [docs/archive/README.md](docs/archive/README.md) | **Historical records**: production audits, release notes, and verification evidence; not current documentation |
| [CHANGELOG.md](CHANGELOG.md) | Release change index |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Development setup, pre-submit checks, and pull request process |
| [SECURITY.md](SECURITY.md) | Vulnerability reporting and deployer security responsibilities |
| [AGENTS.md](AGENTS.md) | Repository conventions and verification commands for contributors and coding agents |

## Project layout

```text
aster-ai-helpdesk/
├── backend/
│   ├── cmd/server/                  # Startup and dependency wiring: config → migrations → seeds → HTTP
│   ├── cmd/retention/               # aster-retention retention-cleanup CLI
│   └── internal/
│       ├── app/                     # Routes and middleware wiring
│       ├── identity/                # Users, dual-session auth, RBAC, revocable sessions
│       ├── profile/                 # Service profile and revision history
│       ├── knowledge/               # FAQs/source documents, publishing, retrieval, evaluation, vector sync
│       ├── conversation/            # Chat orchestration, messages, tickets, ratings, exports, channels, SSE
│       ├── analytics/               # Read-only operational aggregates
│       ├── audit/                   # Admin write audit log
│       ├── apikey/                  # Read-only scoped API keys
│       ├── widget/                  # Website widget and visitor sessions
│       ├── webhook/                 # Webhook subscriptions, signed outbox, delivery worker
│       ├── demo/                    # Optional demo-data fixtures
│       └── platform/                # ai/cache/config/database/httpx/observability/realtime/vector infrastructure
├── frontend/
│   ├── public/embed.js              # Website embed SDK
│   └── src/
│       ├── app/                     # Entry points, routes, and providers
│       ├── features/                # auth / conversation / embed / admin
│       └── shared/                  # Generic infrastructure with no business semantics
├── docs/
│   ├── README.md                    # Documentation hub
│   ├── ARCHITECTURE.md / API.md / DEPLOYMENT.md
│   └── archive/                     # Archived audits, release notes, and verification evidence
├── scripts/                         # API E2E, RAG evaluation, backup/restore, alert drills
├── evals/golden/                    # Fixed RAG regression question set
├── ops/prometheus/                  # Optional Prometheus alert rule examples
├── .github/workflows/               # CI and tag-triggered release workflow
├── docker-compose.yml               # Default stack (only web is published)
├── docker-compose.dev.yml           # Local development port overrides (127.0.0.1 only)
├── .env.example                     # Environment template (no real secrets)
├── CHANGELOG.md / CONTRIBUTING.md / SECURITY.md / AGENTS.md
└── LICENSE (MIT)
```

## Development and verification

You need Go 1.25+, Node.js 22+, and npm (Docker alone is enough for the full container stack). Install frontend dependencies once before running frontend checks: `npm --prefix frontend ci`.

```bash
# Backend
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...
node scripts/check-go-coverage.mjs 20

# Frontend
npm --prefix frontend test
npm --prefix frontend run build   # tsc --noEmit && vite build
```

Frontend development:

```bash
# Infrastructure and API (dev override: API is exposed on 127.0.0.1:18088; dependency ports are in docker-compose.dev.yml)
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build postgres redis qdrant api

# The Vite dev server proxies /api to 127.0.0.1:18088
npm --prefix frontend install
npm --prefix frontend run dev
```

API E2E and the RAG/backup drills require a running disposable environment (see section 10 of [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) or [.github/workflows/ci.yml](.github/workflows/ci.yml)) and administrator credentials. They write test data, so **never run them against a production database**. Examples:

```bash
node --env-file=.env scripts/e2e-api.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-extended.mjs http://127.0.0.1:18088
node --env-file=.env scripts/eval-rag.mjs http://127.0.0.1:18088 \
  --dataset evals/golden/general-support.json --seed-fixtures
node scripts/verify-backup-restore.mjs
```

See [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) and [CONTRIBUTING.md](CONTRIBUTING.md) for the remaining scripts, expected checks, and caveats.

## Contributing

Issues and pull requests are welcome. Start with [CONTRIBUTING.md](CONTRIBUTING.md), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), and [AGENTS.md](AGENTS.md). Changes to APIs or schemas must update documentation, tests, and callers together. Report security vulnerabilities privately as described in [SECURITY.md](SECURITY.md); do not post exploitation details publicly.

## License

This project is licensed under the [MIT License](LICENSE).
