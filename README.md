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

### Account security

- Accounts are password-protected; each session is a JWT signed with your `JWT_SECRET`. Anyone who knows that secret can mint a token for any account, so treat it like a database password: set it to a long random value, never commit it, and rotate it if it leaks (rotating invalidates all existing sessions).
- Bank credentials are never seen by the application; SimpleFin only provides read-only transaction feeds.
- The nightly database backups stored on GitHub are encrypted via `openssl aes-256-cbc`. They cannot be read without the `BACKUP_PASSWORD`.
