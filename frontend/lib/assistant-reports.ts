import { shiftedMonth } from "./budget-month";

export const reportNames = {
  spending: "Spending by category",
  budget: "Budget vs. actual",
  optimize: "Budget & savings plan",
  cashflow: "Cash flow · 6 months",
  forecast: "Cash forecast & what-if",
  retirement: "Wealth & retirement",
  net_worth: "Net worth · 6 months",
  subscriptions: "Subscription payments",
  goals: "Savings goals",
};
export type ReportTool = keyof typeof reportNames;

export interface RetirementOptions {
  age?: number;
  extra_monthly_cents?: number;
  return_bps?: number;
  annual_spend_cents?: number;
}

// Empty inputs keep saved assumptions. An explicit 0% return is meaningful.
export function retirementFromForm(form: FormData): RetirementOptions {
  const result: RetirementOptions = {};
  if (form.get("age")) result.age = Number(form.get("age"));
  if (form.get("extra")) result.extra_monthly_cents = Math.round(Number(form.get("extra")) * 100);
  if (form.get("return")) result.return_bps = Math.round(Number(form.get("return")) * 100);
  if (form.get("spend")) result.annual_spend_cents = Math.round(Number(form.get("spend")) * 100);
  return result;
}

export interface SavingsOptions {
  max_cut_percent: number;
  target_cents?: number;
  goal_id?: string;
}

export const defaultSavings: SavingsOptions = { max_cut_percent: 25 };

export function savingsFromForm(form: FormData): SavingsOptions {
  const options = { max_cut_percent: Number(form.get("limit")) };
  switch (form.get("mode")) {
    case "amount": return { ...options, target_cents: Math.round(Number(form.get("amount")) * 100) };
    case "goal": return { ...options, goal_id: String(form.get("goal")) };
    default: return options;
  }
}

export interface CashScenario {
  income_delta_cents: number;
  spending_delta_cents: number;
  purchase_cents: number;
  purchase_month: number;
}

export interface ForecastOptions {
  months: number;
  opening_cents?: number;
  scenarios: CashScenario[];
}

export function defaultForecast(question = ""): ForecastOptions {
  const duration = question.match(/\b(3|6|12|three|six|twelve)[ -]months?\b/i)?.[1].toLowerCase();
  const months = duration === "three" || duration === "3" ? 3 :
    duration === "twelve" || duration === "12" || /\bnext year\b/i.test(question) ? 12 : 6;
  return { months, scenarios: [] };
}

// The editor validates ranges and cent precision before submit. Option keys
// stay stable even if the first of two scenarios was removed.
export function forecastFromForm(form: FormData, months: number, keys: number[]): ForecastOptions {
  const cents = (field: string) => Math.round(Number(form.get(field)) * 100);
  return {
    months,
    opening_cents: form.get("opening") ? cents("opening") : undefined,
    scenarios: keys.map(key => {
      const purchase = cents("purchase" + key);
      return {
        income_delta_cents: cents("income" + key),
        spending_delta_cents: cents("spending" + key),
        purchase_cents: purchase,
        purchase_month: purchase ? Number(form.get("when" + key)) : 0,
      };
    }),
  };
}

export interface ReportPreview {
  retirement?: {
    label: string;
    age: number;
    projected: string;
    target: string;
    funded: string;
    shortfall?: string;
    surplus?: string;
    required_monthly?: string;
  }[];
  savings?: {
    target: string;
    reduction: string;
    gap: string;
    before: string;
    after: string;
    goal?: string;
  };
  source: string;
  note: string;
  columns: string[];
  rows: string[][];
  digest: string;
  projections?: {
    label: string;
    assumptions: string;
    ending_cash: string;
    difference?: string;
    first_shortfall?: string;
  }[];
}

// The primary intent determines which editor gets the parsed assumptions.
export function suggestReport(question: string): ReportTool | undefined {
  if (/\b(retire|retiring|retirement|financial independence|financially independent|nest egg|401\(?k\)?|roth ira|employer match|withdrawal rate)\b/i.test(question)) return "retirement";
  if (/\b(forecasts?|projected|projections?|what[ -]if|can I afford|shortfalls?|next (?:3|6|12|three|six|twelve) months|next year|planned expenses?|upcoming bills?|cash ?flow next month)\b/i.test(question)) return "forecast";
  if (/\b(optimi[sz](?:e|ing|ation)|rebalanc(?:e|ing)|cut back|(?:cut|reduce) (?:my )?(?:costs|expenses|spending)|save more|savings plan|free up|fund (?:my |a )?(?:savings )?goals?)\b|\bsave\s+(?:an extra\s+)?\$?\d/i.test(question)) return "optimize";
  if (/\b(subscriptions?|recurring bills?)\b/i.test(question)) return "subscriptions";
  if (/\b(net worth|assets?|liabilities|debts?)\b/i.test(question)) return "net_worth";
  if (/\b(goals?|targets?)\b/i.test(question)) return "goals";
  if (/\b(budgets?|budgeted|overspent|over budget|allocations?|unbudgeted|needs|wants)\b/i.test(question)) return "budget";
  if (/\b(cash ?flow|income|inflows?|outflows?|surplus|deficit|averages?|six months|6 months)\b/i.test(question)) return "cashflow";
  if (/\b(spend|spending|spent|expenses?|categories)\b/i.test(question)) return "spending";
}

export function suggestedMonth(question: string, current: string) {
  const explicit = question.match(/\b(\d{4}-(?:0[1-9]|1[0-2]))\b/)?.[1];
  if (explicit && explicit <= current) return explicit;
  if (/\b(last|previous) month\b/i.test(question) && !/\bthis month\b/i.test(question)) return shiftedMonth(current, -1);
  return current;
}
