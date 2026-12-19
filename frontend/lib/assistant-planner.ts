import { budgetMonthOffset, shiftedMonth } from "./budget-month";
import {
  defaultForecast, defaultSavings, suggestReport, suggestedMonth,
  type CashScenario, type ForecastOptions, type ReportTool, type RetirementOptions, type SavingsOptions,
} from "./assistant-reports";

export const maxReports = 4;
export interface ReportRequest {
  tool: ReportTool;
  month: string;
  forecast?: ForecastOptions;
  savings?: SavingsOptions;
  retirement?: RetirementOptions;
}

export interface ReportPlan {
  reports: ReportRequest[];
  notice?: string;
}

const monthNames = ["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"];
const monthPattern = /\b(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\b(?:\s+([0-3]?\d)(?:st|nd|rd|th)?\b,?)?(?:\s+((?:19|20)\d\d))?/gi;
const numbers = ["zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"];
const monthlyPattern = /\b(monthly|per month|each month|every month|a month)\b|\/\s*mo(?:nth)?\b/i;
const otherFrequency = /\b(daily|weekly|biweekly|annually|yearly|(?:a|per|each|every) (?:day|week|year))\b|\/\s*(day|week|wk|year|yr)\b/i;

interface Period { month: string; day?: number }

// Historical reports use the most recent occurrence, purchases the next one.
// A named month without a day uses its first day in a rolling forecast.
function periods(text: string, today: string, forward: boolean): Period[] {
  const current = today.slice(0, 7);
  const found: Period[] = [];
  for (const m of text.matchAll(/\b((?:19|20)\d\d-(?:0[1-9]|1[0-2]))(?:-(\d\d))?\b/g)) {
    found.push({ month: m[1], day: m[2] ? Number(m[2]) : undefined });
  }
  for (const m of text.matchAll(monthPattern)) {
    if (m[1].toLowerCase() === "may" && !m[2] && !m[3] && !/\b(in|by|for|during|last|next|and|vs)\s+$/i.test(text.slice(0, m.index))) continue;
    const index = monthNames.indexOf(m[1].slice(0, 3).toLowerCase());
    const day = m[2] ? Number(m[2]) : undefined;
    const offset = index + 1 - Number(current.slice(5));
    let year = Number(m[3] ?? current.slice(0, 4));
    if (!m[3]) {
      if (forward && (offset < 0 || (offset === 0 && day && day < Number(today.slice(8))))) year++;
      if (!forward && offset > 0) year--;
    }
    found.push({ month: year + "-" + String(index + 1).padStart(2, "0"), day });
  }
  if (/\bthis month\b/i.test(text)) found.push({ month: current });
  if (/\b(last|previous) month\b/i.test(text)) found.push({ month: shiftedMonth(current, -1) });
  if (/\bnext month\b/i.test(text)) found.push({ month: shiftedMonth(current, 1) });
  const relative = text.match(/\b(in\s+)?(\d{1,3}|\w+)\s+months?\s*(ago|from now)?\b/i);
  if (relative && (relative[1] || relative[3])) {
    const n = Number(relative[2]) || numbers.indexOf(relative[2].toLowerCase());
    if (n > 0) found.push({ month: shiftedMonth(current, relative[3]?.toLowerCase() === "ago" ? -n : n) });
  }
  return found;
}

// An explicit currency marker prevents years, ages and percentages being
// interpreted as purchases. Multiple amounts need the scenario editor.
function amounts(text: string): number[] {
  const matches = text.matchAll(/(?:\$|\busd\s*)\s*(\d+(?:,\d{3})*(?:\.\d{1,2})?)(k)?\b(?![.,]\d)|\b(\d+(?:,\d{3})*(?:\.\d{1,2})?)\s*(k)?\s*(?:dollars?|usd)\b/gi);
  const explicit = Array.from(matches, m => Math.round(Number((m[1] ?? m[3]).replaceAll(",", "")) * (m[2] || m[4] ? 100000 : 100)));
  if (explicit.length || text.includes("$")) return explicit;
  const bare = text.matchAll(/\b(?:save|spend|afford|free up|cut spending by|invest)\s+(?:an extra |a )?(\d+(?:,\d{3})*(?:\.\d{1,2})?)(k)?\b(?![.,]\d|\s*%|\s*(?:months?|years?|days?|weeks?)\b)/gi);
  return Array.from(bare, m => Math.round(Number(m[1].replaceAll(",", "")) * (m[2] ? 100000 : 100)));
}

function purchasePeriod(today: string, date: Period): number | undefined {
  const offset = budgetMonthOffset(today, date.month);
  if (offset < 0 || offset > 12) return;
  const [y, m] = date.month.split("-").map(Number);
  const last = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const day = date.day ?? 1;
  const anchor = Number(today.slice(8));
  if (day < 1 || day > last || (offset === 0 && date.day && day < anchor)) return;
  const period = Math.max(1, offset + Number(day > Math.min(anchor, last)));
  return period <= 12 ? period : undefined;
}

export function initialReport(tool: ReportTool, current: string): ReportRequest {
  switch (tool) {
    case "forecast": return { tool, month: "", forecast: defaultForecast() };
    case "retirement": return { tool, month: "", retirement: {} };
    case "optimize": return { tool, month: "", savings: defaultSavings };
    case "goals": return { tool, month: "" };
    default: return { tool, month: current };
  }
}

// Resolve locally. The draft is never used in a URL, query key or provider call.
export function planReports(question: string, today: string): ReportPlan {
  const text = question.trim();
  const current = today.slice(0, 7);
  if (!text || /\b(without (?:my )?(?:data|reports?)|no reports?|do(?:n't| not) use my data)\b/i.test(text)) return { reports: [] };
  if (/^(?:what is|what's|define|explain|how does)\b/i.test(text) && !/\b(my|me|our|I|this month|last month)\b|\$/i.test(text)) return { reports: [] };
  const afford = /\b(afford(?:able|ability)?|can I (?:buy|pay for|cover)|enough (?:cash|money) for)\b/i.test(text);
  const primary = suggestReport(text) ?? (afford ? "forecast" : undefined);
  if (!primary) return { reports: [] };
  const tools = new Set<ReportTool>([primary]);
  const purchase = afford && primary !== "retirement";
  if (purchase) {
    tools.add("forecast");
    tools.add("budget");
    tools.add("subscriptions");
  }
  if (/\bbudgets?\b/i.test(text) && primary !== "optimize") tools.add("budget");
  if (/\b(subscriptions?|recurring bills?)\b/i.test(text)) tools.add("subscriptions");
  if (/\bnet worth\b/i.test(text)) tools.add("net_worth");
  if (/\b(?:savings )?goals?\b/i.test(text) && (primary !== "retirement" || /\bsavings goals?\b/i.test(text))) tools.add("goals");
  if (/\bcash ?flow\b/i.test(text) && primary !== "forecast") tools.add("cashflow");
  if (/\b(spend|spending|expenses?|spent)\b/i.test(text) && /\b(and|vs\.?|versus|compare|against|by category)\b/i.test(text)
    && primary !== "retirement" && primary !== "forecast" && primary !== "optimize") tools.add("spending");

  const notices: string[] = [];
  const values = amounts(text);
  const amount = values.length === 1 && values[0] > 0 && values[0] <= 100_000_000_000 ? values[0] : undefined;
  const dates = periods(text, today, tools.has("forecast"));
  const historic = [...new Set(dates.map(d => d.month).filter(m => m >= "1900-01" && m <= current))];
  const reports: ReportRequest[] = [];
  if (values.length && !amount) notices.push("Check the amounts in the editor. No amount was applied.");
  for (const tool of tools) {
    const request = initialReport(tool, current);
    if (request.forecast) {
      const forecast = defaultForecast(text);
      request.forecast = forecast;
      const when = dates.length === 1 ? purchasePeriod(today, dates[0]) : dates.length ? undefined : 1;
      if (when && when > forecast.months) forecast.months = when <= 6 ? 6 : 12;
      if (amount) {
        const scenario: CashScenario = { income_delta_cents: 0, spending_delta_cents: 0, purchase_cents: 0, purchase_month: 0 };
        const monthly = monthlyPattern.test(text);
        const less = /\b(less|reduce|reduced|lower|cut|decreases?|drops?|falls?|lose)\b/i.test(text);
        if (otherFrequency.test(text) || (monthly && dates.length)) {
          notices.push("No change applied. The forecast supports monthly changes starting now or one dated purchase.");
        } else if (monthly && /\b(income|paycheck|salary|raise|earn|pay cut)\b/i.test(text)) {
          scenario.income_delta_cents = less ? -amount : amount;
        } else if (monthly && /\b(spend|spending|expenses?|costs?|bills?|rent|subscriptions?|pay|afford)\b/i.test(text)) {
          scenario.spending_delta_cents = less ? -amount : amount;
        } else if (!monthly && !less && (purchase || /\b(buy|purchase|trip|vacation|spend|one.time|pay for)\b/i.test(text)) && when) {
          scenario.purchase_cents = amount;
          scenario.purchase_month = when;
          notices.push("One-time cost in forecast month " + when + (dates.length ? " for " + dates[0].month : " (assumed)") + ". Check timing in Edit forecast.");
        } else {
          notices.push("No change applied. Set the cost and timing in Edit forecast.");
        }
        if (scenario.income_delta_cents || scenario.spending_delta_cents || scenario.purchase_cents) forecast.scenarios.push(scenario);
      }
      if (!when) notices.push("Choose one future date within 12 months for the forecast.");
    } else if (request.savings) {
      if (amount && /\b(save|savings|free up|cut|reduce|less)\b/i.test(text) && !dates.length && !otherFrequency.test(text) && !/\bfor a\b/i.test(text)) {
        request.savings = { ...defaultSavings, target_cents: amount };
        notices.push("Using a monthly spending reduction. Check it in Edit plan.");
      }
    } else if (request.retirement) {
      const age = text.match(/\b(?:retire(?:ment|ing)?|retiring|financially independent)\s+(?:(?:at|by|when I(?:'m| am))\s+)?(?:age\s+)?(\d{2,3})\b/i);
      if (age && Number(age[1]) >= 30 && Number(age[1]) <= 100) request.retirement.age = Number(age[1]);
      if (amount && /\b(extra|more|additional|increase)\b/i.test(text) && monthlyPattern.test(text)) request.retirement.extra_monthly_cents = amount;
      else if (amount && /\b(spend|spending|expenses?)\b/i.test(text) && /\b(annual|annually|yearly|per year|a year)\b/i.test(text)) request.retirement.annual_spend_cents = amount;
      const rate = text.match(/(-?\d{1,2}(?:\.\d{1,2})?)%\s+(?:annual |expected )?(?:returns?|growth)\b/i);
      if (rate) request.retirement.return_bps = Math.round(Number(rate[1]) * 100);
    } else if (tool !== "goals") {
      if (!tools.has("forecast") && dates.some(d => d.month > current)) {
        if (!notices.length) notices.push("Historical reports only cover months through today. Check the selected month.");
      }
      const months = historic.length ? historic : [suggestedMonth(text, current)];
      for (const month of months) reports.push({ tool, month });
      continue;
    }
    reports.push(request);
  }
  if (reports.length > maxReports) notices.push("Showing the first four reports. Remove one to add another.");
  return { reports: reports.slice(0, maxReports), notice: notices.join(" ") || undefined };
}
