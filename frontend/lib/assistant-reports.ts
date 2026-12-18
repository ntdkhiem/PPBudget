import { shiftedMonth } from "./budget-month";

export const reportNames = {
  spending: "Spending by category",
  budget: "Budget vs. actual",
  cashflow: "Cash flow · 6 months",
  net_worth: "Net worth · 6 months",
  subscriptions: "Subscription payments",
  goals: "Savings goals",
};
export type ReportTool = keyof typeof reportNames;

export interface ReportPreview {
  source: string;
  note: string;
  columns: string[];
  rows: string[][];
  digest: string;
}

// Suggestions never attach data by themselves.
export function suggestReport(question: string): ReportTool | undefined {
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
