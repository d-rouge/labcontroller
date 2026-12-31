# LabController

LabController is the control plane for the trading system. Sign in with a username and password to reach the protected dashboard stub.

## API access policy

**Every operation under `/api` requires a valid session and permission for the operation by default.** The only public operation is `POST /api/auth/login`.

| Operation | Access | Behavior |
| --- | --- | --- |
| `POST /api/auth/login` | Public, same-origin check | Validates JSON credentials and returns `204` with a session cookie. Invalid credentials receive a generic `401`. |
| `GET /api/auth/session` | Valid session | Verifies the account and returns the expiry and a non-secret identifier for partitioning browser data in memory. |
| `POST /api/auth/logout` | Valid session and trusted origin | Revokes the database session and expires the cookie. |
| `GET`, `POST /api/bots`, `GET`, `PUT /api/bots/{botId}` | `user` or `admin` role, own bots only | Lists, saves, reads and changes bot configurations. A bot of another account returns the same `404` as a missing one. |
| `GET /api/bot-runs`, `GET /api/bots/{botId}/run`, `/results`, `/trades`, `/trades/{tradeId}` | `user` or `admin` role, own bots only | State, results and trades of the bots, read from the bot controller. |
| `POST /api/bots/{botId}/start`, `/pause`, `/resume`, `/stop` | `user` or `admin` role, own bots only | Commands for the bot controller. Starting requires the current revision. |
| `GET /api/bots/{botId}/audit` | `user` or `admin` role, own bots only | Result of the last daily comparison between an exchange bot and the exchange. |
| `GET`, `POST /api/exchange-accounts`, `DELETE /{exchangeAccountId}`, `POST /{exchangeAccountId}/keys`, `DELETE /{exchangeAccountId}/keys/{exchangeKeyId}` | `user` or `admin` role, own exchange accounts only | Testnet accounts and API wallet keys, kept by the bot controller. A key is never returned. |
| `GET`, `POST /api/backtests`, `GET /api/backtests/{backtestId}`, `/report`, `/trades`, `POST /api/backtests/{backtestId}/cancel` | `user` or `admin` role, own backtests only | Queues, lists, reads and cancels backtests on the bot controller. A backtest of another account returns the same `404` as a missing one. |
| `GET /api/portfolio`, `GET /api/analysis` | `user` or `admin` role, own bots only | Capital, positions and results of all the bots together, and the analysis of their closed trades. Different modes are never added together. |
| `GET /api/markets` | `user` or `admin` role | Markets with their highest leverage, at most a minute old: Lighter for paper bots, Hyperliquid testnet with `mode=testnet`. |
| `GET`, `POST /api/journal/entries`, `GET`, `PUT`, `DELETE /api/journal/entries/{entryId}` | `user` or `admin` role, own notes only | Lists and filters, saves, reads, changes and deletes journal notes. A note of another account returns the same `404` as a missing one. |
| `GET /api/assistant`, `POST /api/assistant/questions`, `/api/assistant/settings` | `user` or `admin` role, own data and key only | State of the AI assistant, questions to it, and the account's AI service, key and daily limit. The assistant can only read, with the permissions of whoever asks. |
| `GET`, `POST /api/accounts`, `PATCH /api/accounts/{accountId}` | `admin` role | Lists and creates accounts, and suspends or reactivates them. |

An account has one of two roles. A `user` manages only their own bots and journal. An `admin` does the same and also manages accounts, without access to other accounts' bots or notes. The server takes the owner from the session and never from the request. Operations without a declared permission are denied.

Bots are saved configurations of the EMA/ATR strategy. A paper bot simulates trades on public prices. A testnet bot sends orders to Hyperliquid testnet, with test money, from the account and with the key chosen in its form. Trading with real money is not available. Each one carries the limits its owner chose: risk per trade, maximum daily loss, maximum drawdown, trades per day and leverage. The panel sets no maximum of its own, except that losses stop at 100% and the risk per trade cannot exceed the daily loss. Users list, create and edit their bots from the Bot page. From its page they start it, pause it (no new entries, the open position is still managed), stop it and read its results and trades. Each update must carry the revision it is based on, and an outdated one returns `409`. There are no screens for LabController accounts yet.

The Conti page registers exchange accounts and the keys of their API wallets, one for each bot. The panel passes a key to the bot controller once, over the connection described below, and neither stores nor logs it. The controller encrypts it and gives it only to the bot that uses it. The panel keeps only the IDs of the account and key of each bot. The first start of a testnet bot leaves it paused until its owner resumes it. Two active bots cannot share a key, or a market of the same exchange account. After 00:15 UTC the controller compares each testnet bot with the exchange, and the page of the bot shows the result.

The Portafoglio page adds up the results of all the bots of a mode: assigned capital, current value, open positions and closed trades. The totals are the exact sums of the values that the bot controller returns for each bot. Bots that were never started are listed but not counted, and bots whose saved results cannot be read are reported as missing from the totals. The Analisi page covers the trades closed in a period, by day in UTC: net result, share of winning trades, largest fall of the cumulative result, and results by bot, market, direction and exit reason. It reads at most 10,000 trades at once and asks for a shorter period above that. The panel stores none of these values. When the bot controller does not answer, both pages say so instead of showing old values.

The Backtest pages try a strategy on the past prices and funding of the venue. The bot controller queues the backtests, runs them as separate low-priority processes and stores their results, so the panel keeps no copy and a page can be closed while one runs. A cancelled backtest leaves no results, and a failed one stays failed until it is started again as a new one. Up to four completed backtests can be compared side by side. The EMA/ATR strategy can become a paper bot from the page of its backtest. The Regime Router strategy runs only in backtests, and the pages say so. The assumptions of the simulation are listed with each result. Backtests need a bot controller that has the backtest API.

A journal note has a day, a title, plain text and up to 10 tags, and can refer to one of its owner's bots. With a bot, a note can also carry the ID of one of its trades. The panel stores that ID as opaque text and does not check that the trade exists. A note opens the trade it refers to. The Journal pages list and filter the notes, and create, show, change and delete them. Unsaved text survives a session check, and typing extends the session until its absolute limit.

The Assistente page answers questions about the user's own bots, portfolio, closed trades, backtests and, when the user allows it for that question, journal notes. See [AI assistant](#ai-assistant).

The server checks access before invoking the route handler. The [OpenAPI contract](api/openapi.yaml) applies session-cookie security by default and sets `security: []` on login. New API operations inherit that protection and must also check permissions for their action and resource. API errors use `application/problem+json`. SPA routes such as `/login`, `/dashboard` and `/journal` serve a generic HTML shell. Protected screens render after the server verifies the session.

The bot controller of ferrobot runs the bot processes. The panel calls its private API with one token for all users, so it checks the owner of a bot in its own database before every call and passes that owner on. Traffic is plain HTTP and carries the keys that users add: keep both on the loopback interface or a private network. When the controller does not answer, the panel shows the bots as unreachable and never the last known state. An open bot page reads the state every few seconds, which also keeps the session from expiring for inactivity. The absolute session limit still applies.

## Configuration

Use Go 1.27.5, Node.js 24.22.1, npm 11.19.1, and PostgreSQL 17. The backend uses pgx and supports standalone servers. TimescaleDB is not required for authentication. Install frontend dependencies with `cd frontend && npm ci`.

| Variable | Value |
| --- | --- |
| `APP_MODE` | `development` or `production`. In development the server listens on loopback. |
| `PUBLIC_ORIGIN` | Browser origin without a path or trailing slash. Production requires HTTPS. In development, HTTP is allowed on loopback. |
| `LISTEN_ADDR` | Private API listen address. Defaults to `127.0.0.1:8080`. |
| `DATABASE_URL` | PostgreSQL URI for the application role. Production requires `sslmode=verify-full` and a trusted CA. |
| `DATABASE_MIGRATION_URL` | PostgreSQL URI for a migration role. When set on API startup, migrations run before the server starts. Also used by `make migrate`. |
| `DATABASE_ACCOUNT_URL` | PostgreSQL URI for the administrator role used to create local accounts. |
| `LABCONTROLLER_USERNAME`, `LABCONTROLLER_PASSWORD` | Optional credentials for a single development account. Set both with `APP_MODE=development`. |
| `CONTROLLER_URL`, `CONTROLLER_TOKEN` | Address (scheme and host) and token of the [bot controller](https://github.com/d-rouge/ferrobot/blob/main/docs/CONTROLLER.md). Set both, or neither to use the panel without starting bots. |
| `ASSISTANT_ENCRYPTION_KEY` | 32 random bytes in base64, for example from `openssl rand -base64 32`. Encrypts the AI service keys of the users. Without it nobody can store one and the assistant stays off. |
| `ASSISTANT_TEST_URL` | Loopback address of a stand-in for the AI services. Only for tests, with `APP_MODE=development`. |
| `SPA_DIR` | Path to the Vite build. Required in production. |
| `SESSION_IDLE`, `SESSION_ABSOLUTE` | Idle and absolute session limits. Defaults are `30m` and `8h`. |

When `DATABASE_MIGRATION_URL` is provided, the API connects with that separate identity, applies pending migrations, closes the migration connection and verifies the schema before accepting requests. A failure prevents startup. Both URLs must identify the same host, port, database and effective schema. Without this variable, the API checks the existing schema and does not apply migrations. The migration role needs permission to create schema objects. Configure its default privileges so newly created objects are accessible to the other roles: the runtime role needs SELECT on `lab_schema_migrations`, SELECT, INSERT and UPDATE of the `active` column on `lab_accounts`, SELECT, INSERT and UPDATE on `lab_bots`, and SELECT, INSERT, UPDATE and DELETE on `lab_journal_entries`, `lab_assistant_settings` and `lab_sessions`; the account role needs SELECT on `lab_schema_migrations`, SELECT, INSERT and UPDATE of the `role` column on `lab_accounts`, and SELECT and DELETE on `lab_sessions`. Grant schema USAGE to both roles. PostgreSQL default privileges cannot cover single columns, so grant those two after the migration that creates them, with your role names:

```sql
GRANT UPDATE (active) ON lab_accounts TO runtime_role;
GRANT UPDATE (role) ON lab_accounts TO account_role;
```

Run `make migrate` separately when the deployment manages migrations outside the application.

Create the first administrator with `account create <username> admin`. Without a role, the command creates a `user`. Administrators can then manage accounts through the API. `account set-role <username> <admin|user>` changes a role and signs the account out.

Schema version 2 gives every existing account the `user` role. After upgrading, extend the grants above and promote an administrator with `account set-role`. Version 3 adds risk limits to bots. Bots saved before it get 0.5% risk per trade, 2% daily loss, 5% drawdown, 4 trades per day and leverage 1. Version 4 adds the journal, which needs its own grant for the runtime role. Version 5 adds the trade reference to notes. Version 6 adds the AI service keys of the users, which also need a grant for the runtime role.

Usernames are case-insensitive, and passwords must contain at least 15 characters. PostgreSQL stores an Argon2id hash with a random salt. To revoke access, suspend the account: its sessions end at once and its bots and notes are kept. PostgreSQL refuses to delete an account that owns bots or notes. Sessions are bound to the account ID, so recreating the same username creates a separate identity. The server checks expiry on every request, and a bounded background task removes expired sessions. HTTPS session cookies use the `__Host-` prefix. [OWASP Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

Configure MFA at the trusted ingress before exposing the panel publicly. Serve the SPA and APIs on the same HTTPS origin and keep the Go listener private. The application limits login attempts per process. Configure ingress rate limiting when running multiple replicas.

Existing MongoDB accounts and sessions are not imported automatically. Re-provision accounts in PostgreSQL and sign in again after switching.

## AI assistant

Each user chooses OpenAI, Anthropic or DeepSeek in the panel and enters their own API key, model and daily limit. Until then the assistant is off for that user, and nothing of theirs goes to an AI service.

**Keys.** Set `ASSISTANT_ENCRYPTION_KEY` through the deployment's secret mechanism and back it up apart from the database. The API removes it from its environment at startup. User keys are stored with AES-256-GCM, tied to their owner and service. The API never returns or logs them, and administrators cannot use them. Someone who holds both the database and the encryption key can decrypt them. If the encryption key changes, each user must enter their key again. Suspending an account keeps its key; the user can delete it from the panel.

**What leaves the panel.** For each question, the chosen service receives the question, up to six earlier exchanges of the conversation, and the data that the model asks to read: configuration, state, results and trades of the user's bots, their backtests, and journal notes only when the user ticks the option for that question. Usernames, passwords, sessions, tokens and exchange keys are never part of it. The settings page tells where each service keeps the data, with links to its rules, and the question page names the service. If the service changes in the meantime, the question is refused. OpenAI is asked not to store the conversation. The panel itself stores none: it stays in the browser's memory until the page is reloaded or the session ends.

**What it can do.** The model gets eight reads and nothing else. Each one is a `GET` that the server sends to its own API as the signed-in user, so it passes the same ownership, permission and validation checks as the browser. There is no operation that starts or stops a bot, changes a setting or writes a note. Text found in the data, such as a note, is passed as data, and the instructions tell the model not to follow it. The page renders answers as plain text.

**Sources.** The server lists what was read for each answer, with filters and time, so the list does not depend on what the model says. Marks such as `[2]` in an answer link to that source. The server removes marks of sources that do not exist, and the page says when an answer cites none. A mark shows which data the model points to, not that its conclusion is right.

**Cost.** Each user pays for their own questions. Each question reads at most 200 KiB of data, makes at most eight calls to the model and takes at most 110 seconds. An account can have one question running, and the panel four. Every accepted question counts toward the daily limit, also when it fails. The counts are in memory, so a restart clears them and several replicas count separately. The log line `assistant usage` has the tokens of each question, without its content. Current prices: [OpenAI](https://developers.openai.com/api/docs/pricing), [Anthropic](https://platform.claude.com/docs/en/about-claude/pricing), [DeepSeek](https://api-docs.deepseek.com/quick_start/pricing).

An answer can take up to two minutes, so set the read timeout of the ingress above that for `/api/assistant/questions`.

To add an AI service, implement the `Provider` interface in `backend/internal/assistant`, list it in `backend/internal/assistant/services` and in the contract, and describe where it keeps the data in `frontend/src/features/assistant/service-facts.tsx`. OpenAI uses its Responses API; Anthropic and DeepSeek use the Messages API. Tests use a stand-in, `backend/internal/assistant/assistanttest`, and never contact the real services.

## Local development

Set the connection settings. The example uses one development role for both operations; provide the password through a suitable secret mechanism.

```sh
export DATABASE_URL='postgres://app_user:<password>@127.0.0.1:5432/trading_app?sslmode=disable'
export DATABASE_MIGRATION_URL="$DATABASE_URL"
```

For a single environment-configured account, choose a password between 15 and 128 characters. Enter it at the prompt in the terminal where you will start the backend.

```sh
export LABCONTROLLER_USERNAME=operator
printf 'Password: '
IFS= read -rs LABCONTROLLER_PASSWORD
printf '\n'
export LABCONTROLLER_PASSWORD
```

With these variables set, the server accepts only the configured account and keeps its Argon2id hash in memory. This account gets a new identity at each restart, so it cannot own bots or notes or manage accounts: those operations return `403`. PostgreSQL stores the sessions. Sign in again after each restart.

To use database accounts, start the server with both login variables unset. After starting it for the first time, create the first account with `(cd backend && APP_MODE=development DATABASE_ACCOUNT_URL="$DATABASE_URL" go run ./cmd/account create operator admin)`.

Start the two processes in separate terminals and open `http://127.0.0.1:5173/login`. Vite proxies `/api` to the Go server at `127.0.0.1:8080`.

```sh
cd backend
APP_MODE=development PUBLIC_ORIGIN=http://127.0.0.1:5173 \
  DATABASE_URL="$DATABASE_URL" go run ./cmd/api
```

```sh
cd frontend
npm run dev
```

## Container image

Run `make image` to build `labcontroller:local` for the local Docker engine. Run `make container-smoke` to build it and verify static assets, login, session checks, and logout against a disposable PostgreSQL container with authentication and TLS.

GitHub Actions builds and tests the image. Successful pushes to `main` produce the `labcontroller-linux-amd64` workflow artifact. Download and extract it, then load the image with `docker load -i labcontroller-linux-amd64.tar`. The archive contains an image tagged with the commit SHA.

Publishing a GitHub Release or pushing a version tag triggers the checks and publishes the tested Linux AMD64 image to GitHub Container Registry. Release tags must use the `x.y.z` format, such as `1.0.0`. Each image receives the version tag and `latest`. A tag push also creates the GitHub Release after the image is published. Pull an image with `docker pull ghcr.io/d-rouge/labcontroller:1.0.0` or `docker pull ghcr.io/d-rouge/labcontroller:latest`. The workflow uses its GitHub token and requires no registry secret.

New GitHub Container Registry packages are private by default. A package owner can change its visibility in the package settings to allow anonymous pulls. Until then, authenticate Docker to GHCR with an account that can read the package and a token with `read:packages` permission.

The image runs as a non-root user and serves the SPA and API on port 8080. It defaults to `APP_MODE=production`. Pass `PUBLIC_ORIGIN`, `DATABASE_URL` and, for automatic startup migrations, `DATABASE_MIGRATION_URL`. Use a private Docker network shared with the trusted HTTPS ingress and give the PostgreSQL connection a trusted CA. Mount a private CA certificate read-only and reference its container path with `sslrootcert` when needed.

For standalone migrations or account creation, override the entrypoint with `/app/migrate` or `/app/account` and supply the matching PostgreSQL credentials. The account command accepts an interactive password or one line on standard input.

## Verification

- `make generate` regenerates the Go and TypeScript API code and the route tree. `make check-generated` checks for edits or new files after regeneration.
- `make check` runs linting, type checking, unit tests, and the Vite build.
- Set `TEST_POSTGRES_URI` to a disposable PostgreSQL database, then run `make integration` and `make race`. The tests create isolated schemas, apply schema migrations, and remove the schemas when finished.
- With the same test URI, install Chromium Headless Shell with `cd frontend && npx playwright install --only-shell chromium` and run `make browser` from the repository root. This builds Go with `CGO_ENABLED=0`, serves Vite's production build on the same origin, starts stand-ins for the bot controller and the AI service, and provisions disposable accounts. Port 8080 must be free; set `LABCONTROLLER_BROWSER_PORT` to use another port.
- `make security` runs govulncheck, the npm audit, and secret scanning across Git history. `make fuzz` fuzzes request body parsing.

Keep credentials in environment configuration or files ignored by Git. Run `git config core.hooksPath .githooks` after cloning to enable the repository's pre-commit and pre-push secret scans. Run `make check-staged-secrets` to scan staged changes manually. The scans redact findings and reject tracked files that match Git's ignore rules.

## Interface

The frontend uses shadcn/ui's `base-nova` style with Base UI and keeps the imported component source in the repository. [shadcn/ui and Base UI](https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default)

The [login illustration](frontend/src/assets/login-terrain.webp) was generated with the built-in ImageGen tool.

> Editorial photographic asset for the left panel of an internal trading research sign-in page. Portrait composition 2:3. A finely machined dark graphite aluminum topographic surface, sculpted as a single sweeping liquid terrain wave made from many fine parallel contour ridges. Dark forest green and charcoal palette with a very restrained muted pale lime edge light, cinematic low-key macro studio photography, tangible fine-grained surface, wide lower center relief with darker shadowy area in upper third for separate HTML typography. Premium understated modern design, sparse composition, crisp detail near the ridge and soft shadows. No text, letters, numerals, watermarks, logos, charts or interface elements.
