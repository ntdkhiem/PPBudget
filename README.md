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

**Auto reports** is on by default for each new question. The browser matches the draft against supported report types, dates and amounts. It requests up to four read-only previews from PPBudget using the selected months and scenario inputs. Preparing previews makes no model calls. The draft stays in the browser until you send.

For example, “Can I afford a $5,000 vacation in June?” prepares a cash forecast with a one-time cost, the current budget and current subscription payments. The forecast already includes scheduled bills and dated planned expenses. The payment report provides historical context. Select each report to review it and, for cloud providers, approve each one separately. Ollama runs locally. Sending makes one request with the complete selection.

- **Change the selection** with **Add report**, the month controls, or the scenario editors. Removing, adding or editing a report switches to manual selection for this question. Re-enable **Auto reports** to rebuild from the draft. Clear the selection or turn off automatic selection to chat without reports.
- **Check the interpretation** before sending. The planner recognizes common English wording, named months, ISO dates, relative months and dollar amounts. Historical reports use the latest occurrence of a named month. A purchase uses the next occurrence, assuming the first day when only a month is given. Forecast periods follow rolling monthly checkpoints. Without a date, purchases default to the first period. Multiple amounts or unsupported dates can require manual editing.
- **Review each preview** after changing the question or selection. Refresh all reports if a figure has changed. One missing approval, failed preview or stale report blocks the entire set. The assistant cannot fetch more records on its own during a reply.

| Report | What the assistant receives |
| --- | --- |
| Spending by category | Outflows by effective month compared with the previous month, excluding transfers and adjusting for linked repayments |
| Budget vs. actual | Allocated, spent and remaining amounts by bucket and budget line, net of refunds, plus unbudgeted spending |
| Budget & savings plan | Monthly target, proposed spending reductions, remaining gap, cash flow before and after, recurring Wants lines and the selected goal's funding requirement |
| Cash flow | Six months of income, outflow and net cash flow ending in the selected month |
| Cash forecast & what-if | Starting cash, assumptions, monthly baseline cash flow, projected balances and the first negative balance for each option |
| Net worth | Six months of assets, signed liabilities and net worth through the selected month |
| Wealth & retirement | Age, net worth, checking and savings total, invested assets, contribution totals, employer match, assumptions and projected retirement outcomes |
| Subscription payments | Payments linked to subscriptions compared with the previous month, excluding upcoming bills |
| Savings goals | Current progress and target dates, using linked balances where available |

Reports include up to 20 named detail rows. Spending and budget totals cover all rows. Category, subscription, budget and goal names may be included. Report queries run in a read-only PostgreSQL transaction scoped to the signed-in administrator. They never trigger budget or subscription rollover. The model has no database connection, SQL access, write tools, or access to account names, raw transaction descriptions, notes or identifiers through these reports.

The API rebuilds each report when you send and compares it with its preview. Each attachment is used once. The answer keeps all source labels and may quote figures. Attach fresh reports for follow-ups that need the full tables.

#### Cash forecasts and what-if comparisons

Choose **Attach report → Cash forecast & what-if** and open **Edit forecast**. Choose 3, 6 or 12 months (default 6). The baseline starts with checking and savings balances as of today. Enter a different starting amount to override them for this preview or if no accounts have those roles.

Use **Add scenario** to compare up to two independent options against the baseline. Enter monthly changes in dollars, starting in month 1, and optionally a one-time cost and its month. For example, enter `-100` under spending for Option A and a `600` purchase in month 2 for Option B. Over six months, A ends $600 above the baseline and B ends $600 below it. Review automatically filled changes in **Edit forecast**.

PPBudget calculates the preview before any model call. It averages active months from the last six completed UTC months, excludes transfers, adjusts for linked repayments and uses the financial plan's income override when set. At least one active month is required. Fewer than three trigger a warning. Scheduled weekly, monthly and yearly bills replace historical payments linked to subscriptions. Unlinked payments can cause double counting. Planned expenses are added once on their target dates.

The table shows baseline income and outflows alongside the cash balance for each option. Each row ends one month further from today, using the last day for shorter months. Negative balances are highlighted. The first shortfall is the first negative balance at the start or a monthly checkpoint. Cash can dip lower between checkpoints. Scenarios are temporary and leave accounts, budgets and plans unchanged. Sending a forecast shares the preview for one message under the same consent rules as other reports.

#### Budget optimization and savings plans

Choose **Attach report → Budget & savings plan**. The initial preview compares average spending with current monthly Wants budgets and proposes cuts to bring overspending back to budget. **Edit plan** lets you set a monthly spending reduction instead, or select a saved goal due in a future month. Check any amount filled from the question.

PPBudget uses active months from the last six completed UTC months. Category spending includes refunds and linked repayments. Net cash flow uses historical income less outflows excluding transfers. The preview warns when fewer than three months have activity. It shows how the proposed cuts would change monthly net cash flow. A deficit absorbs savings first.

The plan considers up to 20 recurring Wants budgets with positive average net expense, ranked by overage and then available cuts. It protects linked subscription payments and leaves Needs, Savings, one-time budgets and unbudgeted spending alone. Check for unlinked bills or irregular expenses before using a suggestion. The default limit is **25%** of each category's spending after linked bills, adjustable from 1% to 100%. For example, with $200 average spending and $40 in linked payments, the default maximum cut is $40. The plan addresses overages first. Only a custom amount or saved goal can lead to further cuts. **Still over** shows each category's remaining overage. **Remaining gap** measures the portion of the requested reduction that the proposed cuts cannot cover.

For a saved goal, PPBudget subtracts the linked account balance through today or the manually recorded progress from the target. It divides the remainder by the number of months from next month through the due month, rounding up to cents. This scenario assigns all historical monthly surplus to that goal and covers any deficit first. It evaluates one goal independently of the Wealth plan's funding order. Only the chosen goal appears in the preview. Budgets, balances, goals and priorities are never changed.

#### Wealth and retirement comparisons

Choose **Attach report → Wealth & retirement**. The first preview uses your saved Wealth profile. Choose **Compare plans** to change retirement age, extra monthly savings outside payroll, expected annual return before inflation, or annual retirement spending. Blank fields keep your existing assumptions. Use **Current plan only** to clear a comparison. Changes never update the Wealth profile or account terms.

The report needs a date of birth and positive gross annual income in **Wealth → Profile**. The report includes age and aggregate dollar amounts. Birth date, salary, account names and identifiers stay out of the report. Only investment accounts contribute to the starting portfolio. Payroll savings and employer match use the Wealth plan calculation. Other mapped investment accounts contribute their recorded monthly amounts. If payroll savings are enabled, the server needs the same current-year contribution limits as Wealth.

PPBudget uses the Retirement page's assumptions, with defaults of age 65, 7% expected annual return, 3% inflation and a 4% withdrawal rate when absent. Annual spending defaults to annualized essentials. The target is annual spending divided by the withdrawal rate. The model compounds at return minus inflation and adds contributions and match at year-end, all in today's dollars. It holds the employer match constant across comparisons.

The preview shows projected investments, the percentage of the target funded and any shortfall or surplus. When there is a gap and time to close it, the required monthly figure includes your existing contributions and excludes employer match. It represents total personal saving. These estimates assume steady returns and omit future tax changes, market volatility, affordability checks and account limits on hypothetical extra savings. Review the preview before sharing it with the assistant.

#### Privacy and usage

Chat sends the question, up to four selected reports, and up to five earlier exchanges from that conversation (16,000 bytes of history) along with the assistant instructions. PPBudget stores completed questions, replies and source labels in PostgreSQL. Report tables are excluded from stored messages and conversation titles. Each conversation stays with its original provider. After switching, start a new chat or switch back to continue an older conversation. Deletion removes the messages and retains usage totals.

Settings shows requests, input and output tokens, and estimated costs by provider for each UTC month. `AI_MONTHLY_LIMIT_CENTS` defaults to 500 US cents per administrator across cloud providers. Ollama costs zero toward the limit. Setting the limit to zero disables all chat requests. PPBudget reserves an estimate before sending and reconciles it with reported usage. A timeout with unknown usage keeps the reservation. Groq counts at standard paid rates even on free accounts, so estimated costs may differ from actual charges. See [Groq model pricing](https://console.groq.com/docs/models) and [OpenAI model pricing](https://developers.openai.com/api/docs/models/gpt-5.4-mini/) when updating rates in `internal/ai/`.

### Account security

- Accounts are password-protected; each session is a JWT signed with your `JWT_SECRET`. Anyone who knows that secret can mint a token for any account, so treat it like a database password: set it to a long random value, never commit it, and rotate it if it leaks (rotating invalidates all existing sessions).
- Bank credentials are never seen by the application; SimpleFin only provides read-only transaction feeds.
- The nightly database backups stored on GitHub are encrypted via `openssl aes-256-cbc`. They cannot be read without the `BACKUP_PASSWORD`.
