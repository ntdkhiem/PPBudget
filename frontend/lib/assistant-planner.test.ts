import { expect, it } from "vitest";
import { planReports } from "./assistant-planner";

const today = "2026-12-19";
const plan = (text: string) => planReports(text, today);
const requests = (text: string) => plan(text).reports;
const tools = (text: string) => requests(text).map(r => r.tool);

it("prepares an affordability comparison across New Year, with budget and payment context", () => {
  const result = plan("Can I afford a $5,000 vacation in June?");
  expect(result.reports.map(r => r.tool)).toEqual(["forecast", "budget", "subscriptions"]);
  expect(result.reports[0].forecast).toEqual({ months: 6, scenarios: [
    { purchase_cents: 500000, purchase_month: 6, income_delta_cents: 0, spending_delta_cents: 0 },
  ] });
  expect(result.notice).toContain("2027-06");
  expect(result.reports[1].month).toBe("2026-12");
  expect(result.reports[2].month).toBe("2026-12");
});

it("matches rolling checkpoints, extending the horizon and handling month ends", () => {
  expect(requests("Can I afford a $2.5k trip on June 20, 2027?")[0].forecast).toMatchObject({
    months: 12, scenarios: [{ purchase_month: 7, purchase_cents: 250000 }],
  });
  expect(planReports("What if I spend 500 dollars on February 28?", "2027-01-31").reports[0].forecast?.scenarios[0].purchase_month).toBe(1);
  expect(requests("Can I buy a $990 laptop in three months?")[0].forecast?.scenarios[0].purchase_month).toBe(3);
  expect(requests("Can I afford $1,000 on 2027-03-20?")[0].forecast?.scenarios[0].purchase_month).toBe(4);
  expect(requests("Can I afford a $300 trip next month?")[0].forecast?.scenarios[0].purchase_month).toBe(1);
});

it("leaves ambiguous amounts, invalid dates and dates outside the horizon for review", () => {
  for (const question of ["Can I afford $500 or $600?", "Can I afford $10 in June 2030?",
    "Can I afford a $900 trip February 30?", "Can I afford $10,00 in May?", "What if I spend $20.012?"]) {
    expect(requests(question)[0].forecast?.scenarios, question).toEqual([]);
  }
});

it("selects months, comparisons and multiple distinct reports", () => {
  expect(requests("Compare spending and budget in June 2025")).toEqual([
    { tool: "budget", month: "2025-06" }, { tool: "spending", month: "2025-06" },
  ]);
  expect(requests("Compare my budget in February and April")).toEqual([
    { tool: "budget", month: "2026-02" }, { tool: "budget", month: "2026-04" },
  ]);
  expect(requests("Show my subscriptions two months ago")[0].month).toBe("2026-10");
  expect(requests("Show spending last month vs this month").map(r => r.month)).toEqual(["2026-12", "2026-11"]);
  expect(planReports("My budget in December", "2026-01-03").reports[0].month).toBe("2025-12");
  expect(tools("Review my budget, subscriptions, net worth, goals and cash flow")).toHaveLength(4);
  expect(tools("Show my budget and budget again")).toEqual(["budget"]);
  expect(tools("Hello!")).toEqual([]);
  expect(tools("What is a budget?")).toEqual([]);
  expect(tools("Show my upcoming bills and planned expenses")).toEqual(["forecast"]);
  expect(tools("Explain my budget without reports")).toEqual([]);
});

it("fills only supported amounts in the matching editors", () => {
  expect(requests("How can I save an extra $125.35 each month?")[0].savings?.target_cents).toBe(12535);
  expect(requests("Can I save 500 a month?")[0].savings?.target_cents).toBe(50000);
  expect(requests("Can I save 10% a month?")[0].savings?.target_cents).toBeUndefined();
  expect(requests("What if I cut spending by $200 per month?")[0].forecast?.scenarios[0].spending_delta_cents).toBe(-20000);
  expect(requests("Can I afford $200/month for rent?")[0].forecast?.scenarios[0].spending_delta_cents).toBe(20000);
  expect(requests("Can I afford $200/week for rent?")[0].forecast?.scenarios).toEqual([]);
  expect(requests("What if I spend $150 less?")[0].forecast?.scenarios).toEqual([]);
  expect(requests("What if my income increases by USD 450 monthly?")[0].forecast?.scenarios[0].income_delta_cents).toBe(45000);
  expect(requests("What if I retire at 60 and save an extra $500 a month at 5.25% annual return?")[0].retirement)
    .toEqual({ age: 60, extra_monthly_cents: 50000, return_bps: 525 });
  expect(requests("Can I afford retirement at age 62 on $55,000 annual spending?")).toEqual([
    { tool: "retirement", month: "", retirement: { age: 62, annual_spend_cents: 5500000 } },
  ]);
  expect(requests("What if I retire at 60 or 65?")[0].retirement?.extra_monthly_cents).toBeUndefined();
});
