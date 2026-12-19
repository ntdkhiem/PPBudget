import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Paperclip, RefreshCw, X } from "lucide-react";
import { format } from "date-fns";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { providerNames, type Provider } from "@/hooks/useAssistant";
import { apiFetch, getStoredToken } from "@/lib/api";
import {
  defaultForecast, defaultSavings, reportNames, suggestReport, suggestedMonth,
  type ForecastOptions, type ReportPreview, type ReportTool, type RetirementOptions, type SavingsOptions,
} from "@/lib/assistant-reports";
import { cn, formatDate } from "@/lib/utils";
import { ForecastEditor } from "./forecast-editor";
import { SavingsEditor } from "./savings-editor";
import { RetirementComparison, RetirementEditor } from "./retirement-editor";

export function useReportAttachment(provider?: Provider) {
  const current = format(new Date(), "yyyy-MM");
  const [tool, setTool] = useState<ReportTool>();
  const [month, setMonth] = useState(current);
  const [consent, setConsent] = useState("");
  const [options, setOptions] = useState(() => defaultForecast());
  const [plan, setPlan] = useState(defaultSavings);
  const [comparison, setComparison] = useState<RetirementOptions>({});
  const forecast = tool === "forecast" ? options : undefined;
  const savings = tool === "optimize" ? plan : undefined;
  const retirement = tool === "retirement" ? comparison : undefined;
  const parameters = forecast ?? savings ?? retirement;
  const dated = tool !== "goals" && !parameters;
  const period = dated ? month : "";
  const preview = useQuery({
    queryKey: ["assistant", "report", tool, period, parameters],
    queryFn: () => parameters
      ? apiFetch<ReportPreview>(`/assistant/report?tool=${tool}`, { method: "POST", body: JSON.stringify(parameters) }, getStoredToken())
      : apiFetch<ReportPreview>(`/assistant/report?tool=${tool}&month=${encodeURIComponent(period)}`, {}, getStoredToken()),
    enabled: !!tool && (!dated || !!period),
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    gcTime: 0,
    retry: false,
  });
  const report = preview.isSuccess ? preview.data : undefined;
  const key = `${provider}:${report?.digest}`;
  const cloud = provider !== "ollama";
  const approved = consent === key;
  function select(next?: ReportTool, question = "") {
    setConsent("");
    setMonth(suggestedMonth(question, current));
    setOptions(defaultForecast(question));
    setPlan(defaultSavings);
    setComparison({});
    setTool(next);
  }
  return {
    tool, month, current, select, preview, report, cloud, approved, provider, forecast, savings, retirement, dated,
    changeRetirement: (value: RetirementOptions) => { setConsent(""); setComparison(value); },
    changeSavings: (value: SavingsOptions) => { setConsent(""); setPlan(value); },
    changeForecast: (value: ForecastOptions) => { setConsent(""); setOptions(value); },
    changeMonth: (value: string) => { setConsent(""); setMonth(value); },
    approve: (value: boolean) => setConsent(value ? key : ""),
    ready: !tool || (preview.isSuccess && !preview.isFetching && (!cloud || approved)),
    payload: tool && report ? { tool, month: period, forecast, savings, retirement, digest: report.digest, cloud_consent: cloud && approved } : undefined,
  };
}

export function ReportTable({ report }: { report: ReportPreview }) {
  const { savings } = report;
  const pinned = (savings || report.projections || report.retirement) && "first:sticky first:left-0 first:bg-slate-50 dark:first:bg-slate-800";
  return (
    <div className={cn("mx-auto space-y-3 rounded-xl border bg-slate-50 p-4 dark:bg-slate-800", !report.projections && "max-w-2xl")}>
      <div className="text-xs font-semibold uppercase tracking-wide text-indigo-600 dark:text-indigo-300">Report preview</div>
      <h3 className="text-base font-semibold">{report.source}</h3>
      {report.retirement && <RetirementComparison plans={report.retirement} />}
      {savings && (
        <section className="space-y-2 text-sm">
          {savings.goal && <p className="font-medium wrap-anywhere">{savings.goal}</p>}
          <dl className="grid gap-2 rounded-lg border bg-background p-3 tabular-nums sm:grid-cols-3">
            <div>
              <dt className="text-xs text-muted-foreground">Monthly cut needed</dt>
              <dd className="text-lg font-semibold">{savings.target}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Proposed cut</dt>
              <dd className="text-lg font-semibold">{savings.reduction}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Remaining gap</dt>
              <dd className={cn("text-lg font-semibold", savings.gap !== "$0.00" && "text-amber-700 dark:text-amber-300")}>{savings.gap}</dd>
            </div>
          </dl>
          <p>Monthly net cash flow · {savings.before} →{" "}
            <strong className={cn(savings.after.startsWith("-") && "text-rose-700 dark:text-rose-300")}>{savings.after}</strong>.
          </p>
        </section>
      )}
      {report.projections && (
        <div className="grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(min(100%,12rem),1fr))]">
          {report.projections.map(plan => (
            <section key={plan.label} className="space-y-1 rounded-lg border bg-background p-3 text-xs">
              <h4 className="font-medium">{plan.label} · Ending cash</h4>
              <p className={cn("text-lg font-semibold tabular-nums", plan.ending_cash.startsWith("-") && "text-rose-600 dark:text-rose-300")}>
                {plan.ending_cash}
              </p>
              {plan.difference && <p>{plan.difference} vs. baseline</p>}
              {plan.first_shortfall
                ? <p className="font-medium text-rose-700 dark:text-rose-300">First negative balance · {formatDate(plan.first_shortfall)}</p>
                : <p>Cash stays at or above $0 on the dates shown.</p>}
              <p className="text-muted-foreground">{plan.assumptions}</p>
            </section>
          ))}
        </div>
      )}
      <p className="text-sm text-slate-600 dark:text-slate-300">{report.note}</p>
      {report.rows.length ? (
        <div className="max-h-56 overflow-auto">
          <table className="w-full text-right text-xs whitespace-nowrap tabular-nums sm:text-sm">
            <thead className="sticky top-0 z-10 bg-slate-50 dark:bg-slate-800"><tr>
              {report.columns.map(name => <th scope="col" className={cn("p-2 first:text-left", pinned)} key={name}>{name}</th>)}
            </tr></thead>
            <tbody>{report.rows.map((row, i) => (
              <tr key={i} className="border-t">
                {row.map((value, j) => <td className={cn("p-2 first:text-left first:font-medium",
                  pinned, (savings || report.retirement) && "first:max-w-32 first:whitespace-normal first:wrap-anywhere",
                  savings && report.columns[j] === "Still over" && value !== "$0.00" && "font-medium text-rose-700 dark:text-rose-300",
                  report.projections && value.startsWith("-") && "text-rose-700 dark:text-rose-300")} key={j}>{value}</td>)}
              </tr>
            ))}</tbody>
          </table>
        </div>
      ) : !savings && <p className="text-sm">No matching records.</p>}
    </div>
  );
}

export function ReportPicker({ attachment, draft, disabled }: {
  attachment: ReturnType<typeof useReportAttachment>; draft: string; disabled: boolean;
}) {
  const { tool, month, current, select, preview, report, provider, cloud } = attachment;
  const suggested = suggestReport(draft);
  return (
    <div className="space-y-2 text-xs">
      <div className="flex flex-wrap items-center gap-2">
        <Select disabled={disabled} value={tool ?? ""} onValueChange={value => select(value as ReportTool, draft)}>
          <SelectTrigger aria-label="Attach a financial report" size="sm" className="max-w-full text-xs">
            <Paperclip className="size-3.5" /><SelectValue placeholder="Attach report" />
          </SelectTrigger>
          <SelectContent>
            {Object.entries(reportNames).map(([value, label]) => <SelectItem key={value} value={value}>{label}</SelectItem>)}
          </SelectContent>
        </Select>
        {!tool && suggested && (
          <Button variant="ghost" size="sm" className="h-8 text-xs text-indigo-600 dark:text-indigo-300"
            disabled={disabled} onClick={() => select(suggested, draft)}>Use {reportNames[suggested]}</Button>
        )}
        {attachment.forecast && <ForecastEditor options={attachment.forecast} onApply={attachment.changeForecast} disabled={disabled} />}
        {attachment.savings && <SavingsEditor options={attachment.savings} onApply={attachment.changeSavings} disabled={disabled} />}
        {attachment.retirement && <RetirementEditor options={attachment.retirement} onApply={attachment.changeRetirement} disabled={disabled} />}
        {tool && attachment.dated && (
          <label className="flex items-center gap-2">
            {tool === "net_worth" || tool === "cashflow" ? "Through" : "Month"}
            <input type="month" aria-label="Report month" className="h-8 max-w-40 rounded-lg border px-2 dark:scheme-dark"
              min="1900-01" max={current} value={month} disabled={disabled}
              onChange={event => attachment.changeMonth(event.target.value)} />
          </label>
        )}
        {tool && <>
          <Button variant="ghost" size="icon-sm" aria-label="Refresh report preview"
            disabled={disabled || preview.isFetching} onClick={() => { attachment.approve(false); preview.refetch(); }}>
            <RefreshCw className={preview.isFetching ? "animate-spin" : ""} />
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label="Remove report" disabled={disabled} onClick={() => select()}><X /></Button>
        </>}
      </div>
      {attachment.savings && !attachment.savings.goal_id && !attachment.savings.target_cents &&
        <p>Use Edit plan to set a dollar amount or choose a savings goal.</p>}
      {tool && (preview.isError ? <p role="alert">{preview.error.message}{" "}
        {attachment.retirement && <Link className="underline" href="/wealth/profile">Open Wealth profile</Link>}
      </p> :
        preview.isFetching ? <p role="status">Loading report…</p> : report && provider ? (
            cloud ? (
              <label className="flex cursor-pointer items-start gap-2">
                <input type="checkbox" className="mt-0.5" checked={attachment.approved} disabled={disabled}
                  onChange={event => attachment.approve(event.target.checked)} />
                Share this report with {providerNames[provider]} for this message. Figures in the answer can appear in later chat history.
              </label>
            ) : <p>Only this message includes the report. Ollama processes it locally.</p>
        ) : <p>Choose a month to preview the report.</p>)}
    </div>
  );
}
