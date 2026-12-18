# PPBudget

PPBudget is a powerful, fully-automated personal finance and budgeting application designed for maximum privacy, zero monthly fees, and robust financial tracking.

It securely connects to your bank accounts, imports your transactions automatically every 12 hours, applies a custom rules engine to auto-categorize your spending, and tracks your net worth—all while running on 100% free-tier cloud infrastructure.

---

## 🚀 Features

- **Automated Bank Sync:** Integrates with SimpleFin to automatically pull transactions from your credit cards and bank accounts.
- **Rules-Based Auto-Categorization:** Create powerful rules (e.g., *If description contains 'Uber', set category to 'Travel'*) that execute automatically during every import.
- **Net Worth Tracking:** Records balance snapshots at every SimpleFin sync (~12 hours), anchoring investment accounts to their current market value. Manual accounts can be updated with the "Update balance" action to reflect their current state.
- **Budgeting Engine:** Set your own allocations for Needs, Wants, and Savings. Each column shows its allocated budget and actual spending as dollar amounts and shares of your expected paycheck. Actual spending turns red when it exceeds the allocation. Recurring budgets project into future months without duplicating database rows.
- **Paycheck Calibration Tool:** Align your budgets and available funds with your actual paycheck schedules.
- **Smart Subscription Tracking:** Detects recurring subscriptions and forecasts your upcoming bills.
- **Linked Transactions:** Handle credit card payments or reimbursements by linking transactions so they don't skew your actual spending/income reports.
- **Email Notifications:** Get daily HTML email summaries of new transactions imported and auto-categorized while you sleep.
- **Automated Backups:** Nightly encrypted `pg_dump` backups of your entire database securely saved to GitHub Actions artifacts.

---

## 🏗️ System Architecture

PPBudget uses a decoupled, serverless-friendly architecture tailored for free-tier cloud deployment:

```mermaid
graph TD
    %% Define Node Styles
    classDef frontend fill:#000,stroke:#fff,stroke-width:2px,color:#fff
    classDef backend fill:#00ADD8,stroke:#fff,stroke-width:2px,color:#fff
    classDef db fill:#3ECF8E,stroke:#fff,stroke-width:2px,color:#fff
    classDef external fill:#F3F4F6,stroke:#6B7280,stroke-width:2px,color:#374151
    classDef automation fill:#2088FF,stroke:#fff,stroke-width:2px,color:#fff

    %% Nodes
    User([User])
    Vercel["Next.js Frontend\n(Vercel)"]:::frontend
    Render["Go REST API\n(Render)"]:::backend
    Supabase[("PostgreSQL DB\n(Supabase)")]:::db
    
    SimpleFin["SimpleFin API\n(Bank Aggregator)"]:::external
    Resend["Resend API\n(Emails)"]:::external
    
    GitHub["GitHub Actions\n(Cron & Backups)"]:::automation

    %% Connections
    User -- "Views Dashboard" --> Vercel
    Vercel -- "REST API Calls" --> Render
    Render -- "Reads/Writes Data" --> Supabase
    
    GitHub -. "Triggers Sync Ping\n(Every 12h)" .-> Render
    GitHub -. "pg_dump Backup\n(Nightly)" .-> Supabase
    
    Render -- "Fetches Transactions" --> SimpleFin
    Render -- "Sends Sync Summary" --> Resend
```

- **Frontend:** Next.js (React) styled with modern TailwindCSS, deployed to **Vercel**.
- **Backend API:** High-performance Go (Golang) REST API, containerized via Docker and deployed to **Render**.
- **Database:** PostgreSQL (with `pgx` driver), hosted on **Supabase** leveraging their IPv4 Transaction Pooler for zero-downtime serverless connectivity.
- **Cron Jobs:** Scheduled via **GitHub Actions** to trigger bank syncs and database backups without requiring a 24/7 running worker instance.

---

## 🔌 3rd-Party Integrations

1. **SimpleFin ($1.50/mo):** The only paid component of this stack. SimpleFin provides a reliable, read-only token to securely fetch transactions from MX/Plaid without selling your data.
2. **Resend (Free):** Sends daily HTML summary emails. The free tier allows 3,000 emails per month.
3. **Supabase (Free):** Provides a generous 500MB free PostgreSQL database.
4. **Render (Free):** Hosts the Go backend. It spins down after inactivity, but GitHub Actions automatically wakes it up before running syncs.
5. **Vercel (Free):** Edge network hosting for the Next.js frontend.

---

## 💰 Cost Breakdown

The entire architecture is designed to cost nothing, with the exception of the data aggregator.

| Service | Purpose | Cost / Month |
| :--- | :--- | :--- |
| **Vercel** | Frontend Hosting | $0.00 |
| **Render** | Backend Go API | $0.00 |
| **Supabase** | PostgreSQL Database | $0.00 |
| **GitHub** | Cron Jobs & Backup Storage | $0.00 |
| **Resend** | Email Notifications | $0.00 |
| **SimpleFin** | Bank Data Aggregation | $1.50 |
| **Total** | | **$1.50 / mo** |

---

## 💻 Running Locally

### Prerequisites
- Go 1.21+
- Node.js 18+
- PostgreSQL 15+ (or Docker)

### 1. Database Setup
```bash
# Create a local postgres database
psql -c 'CREATE DATABASE ppbudget;'

# Apply database migrations (required before starting the API)
make migrate-up
```

### 2. Backend (Go)
```bash
# Set your local environment variables
export DATABASE_URL="postgres://postgres:password@localhost:5432/ppbudget?sslmode=disable"
export FRONTEND_URL="http://localhost:3000"

# Run the API server
go run ./cmd/api
```
*The API will start on `http://localhost:8080`.*

### 3. Frontend (Next.js)
```bash
cd frontend

# Install dependencies
npm install

# Start the dev server
npm run dev
```
*The frontend will start on `http://localhost:3000`.*

---

## ☁️ Production Deployment

### 1. Database (Supabase)
- Create a new project on [Supabase](https://supabase.com).
- Navigate to **Database Settings** -> **Connection Pooling**.
- Copy the **Connection Pooler URL** (Port 6543, IPv4).

### 2. Backend (Render)
- Connect your GitHub repo to [Render](https://render.com) and create a new **Web Service**.
- Select the `Dockerfile` in the root directory.
- Add your Environment Variables:
  - `DATABASE_URL`: Your Supabase Pooler URL *(Note: Append `?default_query_exec_mode=exec` to prevent PgBouncer statement caching errors!)*
  - `FRONTEND_URL`: Your Vercel domain (e.g., `https://ppbudget.vercel.app`)
  - `JWT_SECRET`: **Required.** A long random string used to sign session tokens. Generate one with `openssl rand -base64 48`. The backend refuses to start if this is left at its default when `FRONTEND_URL` is not localhost.
  - `INGEST_API_KEY`: **Required.** A random secure string guarding the ingest endpoints. Must match the `INGEST_API_KEY` GitHub secret in step 4.
  - `RESEND_API_KEY`: Your Resend API key (optional).
  - `RESEND_FROM_EMAIL`: `onboarding@resend.dev` (optional).

### 3. Frontend (Vercel)
- Import your GitHub repo to [Vercel](https://vercel.com).
- Set the **Root Directory** to `frontend`.
- Add Environment Variable:
  - `NEXT_PUBLIC_API_URL`: Your Render backend URL (e.g., `https://ppbudget.onrender.com/api/v1`)

### 4. Automations (GitHub Actions)
To enable auto-syncs and nightly database backups, add the following **Repository Secrets** to your GitHub repository:
- `BACKEND_API_URL`: Your Render URL (no trailing slash).
- `INGEST_API_KEY`: A random secure string (make sure this matches the `INGEST_API_KEY` on Render!).
- `DATABASE_URL`: Your exact Supabase Connection Pooler string.
- `BACKUP_PASSWORD`: A strong password used to AES-256 encrypt your nightly database ZIP files.

---

## 🔒 Security & Privacy

### Invite-only registration

New accounts require an emailed invitation. Existing users can sign in as usual. After applying migration 0037, set `DATABASE_URL` to the intended database and run the following once from the repository root, using the email of an existing account you control.

```sh
go run ./cmd/admin -email owner@example.com
```

For a fresh installation, supply a strong password through the temporary environment variable `PPBUDGET_ADMIN_PASSWORD` and run `go run ./cmd/admin -create -email owner@example.com`. Clear the variable afterwards. Both modes stop if an administrator already exists.

Set `FRONTEND_URL` to the HTTPS address of your frontend (HTTP works on localhost). Configure Resend with `RESEND_API_KEY` and an authorized `RESEND_FROM_EMAIL`, or use `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER` and `SMTP_PASS`. Disable email click tracking for invitation links to keep their fragments intact.

In **Settings → User Invitations**, send an invitation to the approved email. Each link works once and expires in seven days. Resending replaces the previous link. Revoking stops an unused link from creating an account. A failed delivery can be retried with **Resend**. Only the database stores administrator privileges.

### Financial Assistant

Administrators can choose **Ollama**, **Groq**, or **OpenAI** in **Settings → Financial Assistant**. Restart the Go API to apply migrations through 0040 and load the repository root `.env`. Keep keys on the server. Deploy the updated frontend and API together and retire older API instances before enabling local chat. Migration 0039 keeps existing conversations, usage, and enabled accounts on OpenAI.

#### Local chat with Ollama

1. Install [Ollama](https://ollama.com/download) on the machine running the Go API. Set `OLLAMA_NO_CLOUD=1` in **Ollama's own environment** and restart Ollama to [disable its cloud features](https://docs.ollama.com/faq). Start Ollama and run `ollama pull qwen3.5:4b` once to download the model.
2. For a new installation, use the following settings in the root `.env`. No API key is required.

   ```dotenv
   AI_PROVIDER=ollama
   OLLAMA_BASE_URL=http://localhost:11434
   OLLAMA_MODEL=qwen3.5:4b
   AI_MONTHLY_LIMIT_CENTS=500
   ```

3. Restart the API. In Settings, select **Ollama**, choose an installed chat model, and use **Test connection**. Choose **Enable assistant** or **Save changes**, then open a new chat. Refresh the model list after installing more models.

The first reply after startup or an idle period can take over a minute while Ollama loads the model. PPBudget allows three minutes for local chat and one minute for cloud chat. If local requests repeatedly time out, try a smaller model. The connection test checks availability without loading the model into memory.

The API connects to Ollama directly. Loopback addresses and Docker Desktop's `host.docker.internal` are supported. Compose uses `OLLAMA_DOCKER_URL` (default `http://host.docker.internal:11434`) to reach the host. A remote deployment cannot use your laptop's localhost. PPBudget rejects remote Ollama models and does not follow provider redirects.

#### Cloud options

| Provider | Go API environment | Model |
| --- | --- | --- |
| [Groq](https://console.groq.com/docs/your-data) | `GROQ_API_KEY`, optional `GROQ_MODEL` | `openai/gpt-oss-120b` (default) or `openai/gpt-oss-20b` on Groq |
| [OpenAI](https://developers.openai.com/api/docs/guides/your-data/) | `OPENAI_API_KEY` | `gpt-5.4-mini` via Responses with `store: false` |

`AI_PROVIDER` sets the initial choice for administrators without saved preferences. If unset, the initial selection uses OpenAI when its key exists, then Groq when its key exists, otherwise Ollama. Changing this default never changes a saved choice. **Test connection** checks model metadata without sending messages, generating an answer, or verifying credits. Enabling a cloud provider requires confirmation. If a provider fails or its key is removed, requests stop without switching providers.

#### Read-only reports

Choose a starter question or use **Attach report** in the assistant. Typing a question can suggest a report. Select it to load a preview from PPBudget. Choose the month, check the table, and send your question. A cloud provider requires a separate confirmation for each attachment. You can remove a report before sending, or refresh it if the underlying figures have changed.

| Report | What the assistant receives |
| --- | --- |
| Spending by category | Outflows by effective month compared with the previous month, excluding transfers and adjusting for linked repayments |
| Budget vs. actual | Allocated, spent and remaining amounts by bucket and budget line, net of refunds, plus unbudgeted spending |
| Cash flow | Six months of income, outflow and net cash flow ending in the selected month |
| Net worth | Six months of assets, signed liabilities and net worth through the selected month |
| Subscription payments | Payments linked to subscriptions compared with the previous month, excluding upcoming bills |
| Savings goals | Current progress and target dates, using linked balances where available |

Reports include up to 20 named detail rows. Spending and budget totals cover all rows. Category, subscription, budget and goal names may be included. Report queries run in a read-only PostgreSQL transaction scoped to the signed-in administrator. They never trigger budget or subscription rollover. The model has no database connection, SQL access, write tools, or access to account names, raw transaction descriptions, notes or identifiers through these reports.

The API builds the report again when you send and compares it with the preview. If it changed, refresh and review it before sending. Each attachment is used once. The answer keeps its source label and may quote figures. Attach a fresh report for follow-ups that need the full table.

#### Privacy and usage

Chat sends the question, any selected report, and up to five earlier exchanges from that conversation (16,000 bytes of history) along with the assistant instructions. PPBudget stores completed questions, replies and source labels in PostgreSQL. Report tables are excluded from stored messages and conversation titles. Each conversation stays with its original provider. After switching, start a new chat or switch back to continue an older conversation. Deletion removes the messages and retains usage totals.

Settings shows requests, input and output tokens, and estimated costs by provider for each UTC month. `AI_MONTHLY_LIMIT_CENTS` defaults to 500 US cents per administrator across cloud providers. Ollama costs zero toward the limit. Setting the limit to zero disables all chat requests. PPBudget reserves an estimate before sending and reconciles it with reported usage. A timeout with unknown usage keeps the reservation. Groq counts at standard paid rates even on free accounts, so estimated costs may differ from actual charges. See [Groq model pricing](https://console.groq.com/docs/models) and [OpenAI model pricing](https://developers.openai.com/api/docs/models/gpt-5.4-mini/) when updating rates in `internal/ai/`.

### Account security

- Accounts are password-protected; each session is a JWT signed with your `JWT_SECRET`. Anyone who knows that secret can mint a token for any account, so treat it like a database password: set it to a long random value, never commit it, and rotate it if it leaks (rotating invalidates all existing sessions).
- Bank credentials are never seen by the application; SimpleFin only provides read-only transaction feeds.
- The nightly database backups stored on GitHub are encrypted via `openssl aes-256-cbc`. They cannot be read without the `BACKUP_PASSWORD`.
