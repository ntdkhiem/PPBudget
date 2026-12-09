const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1";

export function getStoredToken(): string {
  return typeof window !== "undefined" ? localStorage.getItem("ppbudget_token") || "" : "";
}

/**
 * Query string for the /budgets endpoints: the month ("2026-10") plus the
 * viewer's own date, so "today" is theirs and not the server's UTC one.
 */
export function budgetMonthParams(month: string): string {
  const now = new Date();
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
  return new URLSearchParams({ month, today }).toString();
}

export async function apiFetch<T>(
  endpoint: string,
  options: RequestInit = {},
  token?: string
): Promise<T> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    ...options.headers as Record<string, string>,
  };

  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }

  const res = await fetch(`${API_BASE_URL}${endpoint}`, {
    ...options,
    headers,
    cache: "no-store", // Always fetch fresh financial data
  });

  if (!res.ok) {
    if (res.status === 401 && typeof window !== "undefined" && !endpoint.startsWith("/auth/")) {
      localStorage.removeItem("ppbudget_token");
      window.location.href = "/login";
    }
    const errorBody = await res.json().catch(() => ({}));
    throw new Error(errorBody.error || "API request failed");
  }
  return res.json();
}

// Types matching the Go backend
/**
 * What an account is, as opposed to which side of the balance sheet it is on.
 * The plan reads this: checking and savings are cash, investment is invested,
 * the rest is property or debt. Absent means nobody has said yet.
 */
export type AccountRole =
  | "checking"
  | "savings"
  | "investment"
  | "property"
  | "credit_card"
  | "loan"
  | "mortgage";

export const ACCOUNT_ROLES: Array<{ value: AccountRole; label: string; type: "asset" | "liability" }> = [
  { value: "checking", label: "Checking", type: "asset" },
  { value: "savings", label: "Savings", type: "asset" },
  { value: "investment", label: "Investment or retirement", type: "asset" },
  { value: "property", label: "Property or vehicle", type: "asset" },
  { value: "credit_card", label: "Credit card", type: "liability" },
  { value: "loan", label: "Loan", type: "liability" },
  { value: "mortgage", label: "Mortgage", type: "liability" },
];

export interface Account {
  id: string;
  user_id?: string;
  name: string;
  type: "asset" | "liability" | "income" | "expense" | "equity";
  role?: AccountRole;
  currency?: string;
  current_balance: number; // cents, signed (liabilities negative)
  balance_as_of?: string; // "YYYY-MM-DDT00:00:00Z" — latest non-opening snapshot
  balance_source?: "simplefin" | "manual";
  balance_only: boolean;
  simplefin_id?: string;
  created_at?: string;
  updated_at?: string;
}

export interface BalanceSnapshot {
  id: string;
  account_id: string;
  as_of_date: string | null; // null = opening
  balance: number; // cents
  available_balance?: number;
  source: "opening" | "simplefin" | "manual";
  reported_at?: string;
  created_at: string;
}

export interface Transaction {
  id: string;
  account_id: string;
  amount: number; // cents
  date: string;
  /** First of the month it counts toward, when not the month it posted. */
  budget_month?: string | null;
  description: string;
  notes?: string | null;
  is_reviewed: boolean;
  /** Imported before it posted; the bank may still change its amount or date. */
  is_pending?: boolean;
  awaiting_reimbursement?: boolean;
  running_balance?: number; // cents
  category_id?: string | null;
  effective_amount?: number;
  pays_for?: { transaction_id: string; amount: number }[];
  paid_by?: { transaction_id: string; amount: number }[];
  category?: { id: string; name: string };
  subscription_id?: string;
}

export interface Category {
  id: string;
  name: string;
  type: "income" | "expense" | "transfer";
  transaction_count?: number;
}

/** What POST /categories/{id}/merge repointed at the target. */
export interface CategoryMergeResult {
  transactions: number;
  subscriptions: number;
  rule_actions: number;
  budgets: number;
  deleted_categories: number;
}

// Canonical rules vocabulary. These strings must stay in sync with
// internal/service/rules_vocabulary.go -- the Go test
// TestVocabularyMatchesFrontend fails if they drift.
export type RuleField = "description" | "amount" | "direction" | "account";

export type RuleOperator =
  | "contains"
  | "not_contains"
  | "is_exactly"
  | "starts_with"
  | "ends_with"
  | "matches_regex"
  | "greater_than"
  | "less_than"
  | "not_equals";

export type RuleActionType =
  | "set_category"
  | "set_account"
  | "link_to_subscription"
  | "count_toward_next_month";

export interface RuleCondition {
  id?: string;
  rule_id?: string;
  field: RuleField;
  operator: RuleOperator;
  value: string;
}

export interface RuleAction {
  id?: string;
  rule_id?: string;
  action_type: RuleActionType;
  value: string;
}

export interface RulePreviewSample {
  id: string;
  date: string;
  description: string;
  amount: number;
  current_category_id: string | null;
  new_category_id: string | null;
  current_account_id: string;
  new_account_id: string;
  current_subscription_id: string | null;
  new_subscription_id: string | null;
  current_budget_month: string | null;
  new_budget_month: string | null;
}

export interface RulePreview {
  total_scanned: number;
  match_count: number;
  would_update_count: number;
  samples: RulePreviewSample[];
}

export interface Rule {
  id?: string;
  name: string;
  description?: string;
  trigger_type?: string;
  priority?: number;
  is_active?: boolean;
  strictness?: "all" | "any";
  conditions: RuleCondition[];
  actions: RuleAction[];
  created_at?: string;
  updated_at?: string;
}

export interface Budget {
  id: string;
  name: string;
  category_id: string;
  amount_cents: number;
  period_type: string;
  start_date: string;
  end_date: string;
  bucket?: "needs" | "wants" | "savings";
}

export interface BudgetSummary extends Budget {
  spent_total: number;
  spent_per_day: number;
  left_total: number;
  left_per_day: number;
}

export interface Subscription {
  id: string;
  name: string;
  amount: number; // cents
  billing_cycle: "weekly" | "monthly" | "yearly";
  next_billing_date: string;
  category_id?: string | null;
  /** Posted date of the latest payment linked to it; only GET /subscriptions sets it. */
  last_paid_date?: string | null;
}

export interface NetWorthDataPoint {
  month: string;
  assets: number;
  liabilities: number;
  net_worth: number;
}

/** GET /import/simplefin/status: the latest SimpleFIN import for this user. */
export interface ImportStatus {
  status: "idle" | "running" | "completed" | "error" | string;
  current: number;
  total: number;
  error: string;
  /** SimpleFIN's own messages for the run, e.g. a bank connection needing attention. */
  warnings?: string[];
}

export interface CategorySpend {
  category_id: string | null; // null for uncategorized
  name: string;
  total_spent: number; // cents
}

export interface DashboardSummary {
  in_period: number;
  out_period: number;
  subscriptions_to_pay: number;
  subscriptions_paid: number;
  left_to_spend: number;
  net_worth: number;
}

/** One trailing month of the planning baseline. All amounts in cents, positive. */
export interface PlanningMonth {
  month: string; // ISO timestamp of the month start
  income: number;
  outflow: number;
  needs: number;
  wants: number;
  savings: number;
  /** Outflow in categories with no budget row — the confidence signal. */
  unbucketed: number;
  net_worth: number;
}

export interface PlanningAccount {
  id: string;
  name: string;
  type: string;
  role?: AccountRole;
  balance: number; // cents; liabilities are negative
}

export interface PlanningBaseline {
  months: PlanningMonth[];
  liquid_assets: number;
  total_liabilities: number; // negative
  net_worth: number;
  accounts: PlanningAccount[];
}

