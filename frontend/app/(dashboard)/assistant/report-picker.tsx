import { useState } from "react";
import Link from "next/link";
import { useQueries } from "@tanstack/react-query";
import { Paperclip, RefreshCw, X } from "lucide-react";
import { useDebounce } from "use-debounce";
import { shiftedMonth } from "@/lib/budget-month";
import { initialReport, maxReports, planReports, type ReportPlan, type ReportRequest } from "@/lib/assistant-planner";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { providerNames, type Provider } from "@/hooks/useAssistant";
import { apiFetch, getStoredToken } from "@/lib/api";
import { reportNames, type ReportPreview, type ReportTool } from "@/lib/assistant-reports";
import { cn, formatDate } from "@/lib/utils";
import { ForecastEditor } from "./forecast-editor";
import { SavingsEditor } from "./savings-editor";
import { RetirementComparison, RetirementEditor } from "./retirement-editor";

// The planner is local. Only the structured request for each preview goes to PPBudget.
function previewQuery(request: ReportRequest, enabled: boolean) {
  const { tool, month, forecast, savings, retirement } = request;
  const parameters = forecast ?? savings ?? retirement;
  return {
    queryFn: ({ signal }: { signal: AbortSignal }) => parameters
      ? apiFetch<ReportPreview>(`/assistant/report?tool=${tool}`, { signal, method: "POST", body: JSON.stringify(parameters) }, getStoredToken())
      : apiFetch<ReportPreview>(`/assistant/report?tool=${tool}&month=${encodeURIComponent(month)}`, { signal }, getStoredToken()),
    enabled: enabled && (!!parameters || tool === "goals" || !!month),
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    gcTime: 0,
    retry: false,
  };
}

export function useReportAttachment(draft: string, provider?: Provider) {
  const today = new Date().toISOString().slice(0, 10);
  const current = today.slice(0, 7);
  const [manual, setManual] = useState<ReportRequest[]>();
  const [focus, setFocus] = useState(0);
  const [approvals, setApprovals] = useState<string[]>([]);
  const automatic = manual === undefined;
  const plan: ReportPlan = manual === undefined ? planReports(draft, today) : { reports: manual };
  const requests = plan.reports;
  // Invalidate old selections synchronously. Only debounce the actual reads.
  const signature = JSON.stringify(requests);
  const [settled] = useDebounce(signature, 400);
  const waiting = automatic && signature !== settled && requests.length > 0;
  const duplicates = requests.map((r, i) => requests.some((other, j) =>
    j < i && other.tool === r.tool && other.month === r.month));
  const previews = useQueries({
    queries: requests.map((request, i) => ({
      ...previewQuery(request, !!provider && !waiting && !duplicates[i]),
      queryKey: ["assistant", "report", request, duplicates[i] ? i : null],
    })),
  });
  const cloud = provider !== "ollama";
  const items = requests.map((request, i) => {
    const preview = previews[i];
    const report = !duplicates[i] && preview.isSuccess && !preview.isFetching && !waiting ? preview.data : undefined;
    const key = provider + "/" + report?.digest;
    return { request, preview, report, key, duplicate: duplicates[i], approved: !!report && approvals.includes(key) };
  });
  const index = focus < items.length ? focus : 0;
  const active = items[index];
  const ready = items.every(item => item.report && (!cloud || item.approved));

  function change(next?: ReportRequest[], position = 0) {
    setManual(next);
    setFocus(position);
    setApprovals([]);
  }
  function update(fields: Partial<ReportRequest>) {
    change(requests.map((r, i) => i === index ? { ...r, ...fields } : r), index);
  }
  function add(tool: ReportTool) {
    if (items.length >= maxReports) return;
    const next = initialReport(tool, current);
    while (next.month && requests.some(r => r.tool === tool && r.month === next.month)) {
      next.month = shiftedMonth(next.month, -1);
    }
    change([...requests, next], items.length);
  }
  return {
    items, active, index, current, cloud, provider, ready, automatic, waiting,
    notice: plan.notice,
    source: items.map(item => item.report?.source).join(" • "),
    payload: ready ? items.map(({ request, report, approved }) => ({
      ...request, digest: report!.digest, cloud_consent: cloud && approved,
    })) : [],
    focus: setFocus, update, add,
    reset: () => change(),
    clear: () => change([]),
    remove: () => change(requests.filter((_, i) => i !== index), Math.max(0, index - 1)),
    editDraft: () => {
      setApprovals([]);
      if (automatic) setFocus(0);
    },
    approve: (checked: boolean) => setApprovals(previous =>
      checked ? [...previous, active.key] : previous.filter(key => key !== active.key)),
    refresh: () => {
      setApprovals([]);
      items.forEach(item => { if (item.preview.isEnabled) void item.preview.refetch(); });
    },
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

export function ReportPicker({ attachment, disabled }: {
  attachment: ReturnType<typeof useReportAttachment>; disabled: boolean;
}) {
  const { items, active, index, current, cloud, provider, automatic, update, waiting } = attachment;
  const request = active?.request;
  const selected = items.length;
  const missing = items.findIndex(item => !item.report || (cloud && !item.approved));
  return (
    <div className="space-y-2 text-xs">
      <div className="flex flex-wrap items-center gap-2">
        <Select disabled={disabled || selected >= maxReports} value="" onValueChange={value => attachment.add(value as ReportTool)}>
          <SelectTrigger aria-label="Add financial report" size="sm" className="max-w-full text-xs">
            <Paperclip className="size-3.5" /><SelectValue placeholder={selected ? "Add report" : "Attach report"} />
          </SelectTrigger>
          <SelectContent>
            {Object.entries(reportNames).map(([value, label]) => (
              <SelectItem key={value} value={value} disabled={items.some(({ request: r }) => r.tool === value && !r.month)}>{label}</SelectItem>
            ))}
          </SelectContent>
        </Select>
        <label className="flex cursor-pointer items-center gap-1.5">
          <input type="checkbox" checked={automatic} disabled={disabled}
            onChange={event => event.target.checked ? attachment.reset() : attachment.clear()} />
          Auto reports
        </label>
        {selected > 0 && <>
          <Button variant="ghost" size="icon-sm" aria-label="Refresh all report previews" title="Refresh all reports"
            disabled={disabled || waiting || items.some(item => item.preview.isFetching)} onClick={attachment.refresh}>
            <RefreshCw className={items.some(item => item.preview.isFetching) ? "animate-spin" : ""} />
          </Button>
          {selected > 1 && <Button variant="ghost" size="sm" className="h-7 text-xs" disabled={disabled} onClick={attachment.clear}>Clear all</Button>}
        </>}
      </div>
      {selected > 1 && (
        <div className="flex gap-1 overflow-x-auto pb-1" role="group" aria-label="Report previews">
          {items.map(({ request: r, approved, preview }, i) => (
            <Button key={i} size="sm" className="h-7 max-w-full text-xs" disabled={disabled}
              variant={index === i ? "default" : "outline"} aria-pressed={index === i} onClick={() => attachment.focus(i)}>
              {preview.isError ? "⚠ " : approved ? "✓ " : ""}{reportNames[r.tool]}{r.month && " · " + r.month}
            </Button>
          ))}
        </div>
      )}
      {request && (
        <div className="flex flex-wrap items-center gap-2">
          <strong>{selected > 1 && (index + 1) + " of " + selected + " · "}{reportNames[request.tool]}</strong>
          {request.forecast && <ForecastEditor options={request.forecast} onApply={forecast => update({ forecast })} disabled={disabled} />}
          {request.savings && <SavingsEditor options={request.savings} onApply={savings => update({ savings })} disabled={disabled} />}
          {request.retirement && <RetirementEditor options={request.retirement} onApply={retirement => update({ retirement })} disabled={disabled} />}
          {!request.forecast && !request.savings && !request.retirement && request.tool !== "goals" && (
            <label className="flex items-center gap-2">
              {request.tool === "net_worth" || request.tool === "cashflow" ? "Through" : "Month"}
              <input type="month" aria-label="Report month" className="h-8 max-w-40 rounded-lg border px-2 dark:scheme-dark"
                min="1900-01" max={current} value={request.month} disabled={disabled}
                onChange={event => update({ month: event.target.value })} />
            </label>
          )}
          <Button variant="ghost" size="sm" className="h-7 text-xs" disabled={disabled} onClick={attachment.remove}><X /> Remove</Button>
        </div>
      )}
      {attachment.notice && <p role="status">{attachment.notice}</p>}
      {request?.savings && !request.savings.goal_id && !request.savings.target_cents &&
        <p>Use Edit plan to set a dollar amount or choose a savings goal.</p>}
      {active && (active.duplicate ? <p role="alert">This month is already attached. Choose another month or remove this report.</p> :
        waiting || active.preview.isFetching ? <p role="status">Preparing reports…</p> :
        active.preview.isError ? <p role="alert">{active.preview.error.message}{" "}
          {request.retirement && <Link className="underline" href="/wealth/profile">Open Wealth profile</Link>}
        </p> : active.report && provider ? (
          cloud ? (
            <label className="flex cursor-pointer items-start gap-2">
              <input type="checkbox" className="mt-0.5" checked={active.approved} disabled={disabled}
                onChange={event => attachment.approve(event.target.checked)} />
              Share {active.report.source} with {providerNames[provider]} for this message. Replies may retain figures.
            </label>
          ) : <p>Ollama processes {selected === 1 ? "this report" : "all selected reports"} locally for this message.</p>
        ) : <p>Choose a month to preview the report.</p>)}
      {selected > 1 && missing >= 0 && missing !== index && (
        <button type="button" className="cursor-pointer font-medium text-indigo-600 underline dark:text-indigo-300"
          disabled={disabled} onClick={() => attachment.focus(missing)}>Review {reportNames[items[missing].request.tool]} next</button>
      )}
    </div>
  );
}
