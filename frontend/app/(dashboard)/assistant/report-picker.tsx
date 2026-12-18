import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Paperclip, RefreshCw, X } from "lucide-react";
import { format } from "date-fns";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { providerNames, type Provider } from "@/hooks/useAssistant";
import { apiFetch, getStoredToken } from "@/lib/api";
import { reportNames, type ReportPreview, type ReportTool, suggestReport, suggestedMonth } from "@/lib/assistant-reports";

export function useReportAttachment(provider?: Provider) {
  const current = format(new Date(), "yyyy-MM");
  const [tool, setTool] = useState<ReportTool>();
  const [month, setMonth] = useState(current);
  const [consent, setConsent] = useState("");
  const period = tool === "goals" ? "" : month;
  const preview = useQuery({
    queryKey: ["assistant", "report", tool, period],
    queryFn: () => apiFetch<ReportPreview>(`/assistant/report?tool=${tool}&month=${encodeURIComponent(period)}`, {}, getStoredToken()),
    enabled: !!tool && (tool === "goals" || !!period),
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    gcTime: 0,
    retry: false,
  });
  const report = preview.data;
  const key = `${provider}:${report?.digest}`;
  const cloud = provider !== "ollama";
  const approved = consent === key;
  function select(next?: ReportTool, question = "") {
    setConsent("");
    setMonth(suggestedMonth(question, current));
    setTool(next);
  }
  return {
    tool, month, current, select, preview, report, cloud, approved, provider,
    changeMonth: (value: string) => { setConsent(""); setMonth(value); },
    approve: (value: boolean) => setConsent(value ? key : ""),
    ready: !tool || (preview.isSuccess && !preview.isFetching && (!cloud || approved)),
    payload: tool && report ? { tool, month: period, digest: report.digest, cloud_consent: cloud && approved } : undefined,
  };
}

export function ReportTable({ report }: { report: ReportPreview }) {
  return (
    <div className="mx-auto max-w-2xl space-y-2 rounded-xl border bg-slate-50 p-4 dark:bg-slate-800">
      <div className="text-xs font-semibold uppercase tracking-wide text-indigo-600 dark:text-indigo-300">Report preview</div>
      <h3 className="text-base font-semibold">{report.source}</h3>
      <p className="text-sm text-slate-600 dark:text-slate-300">{report.note}</p>
      {report.rows.length ? (
        <div className="max-h-56 overflow-auto">
          <table className="w-full text-right text-xs whitespace-nowrap tabular-nums sm:text-sm">
            <thead className="sticky top-0 bg-slate-50 dark:bg-slate-800"><tr>
              {report.columns.map(name => <th scope="col" className="p-2 first:text-left" key={name}>{name}</th>)}
            </tr></thead>
            <tbody>{report.rows.map((row, i) => (
              <tr key={i} className="border-t">
                {row.map((value, j) => <td className="p-2 first:text-left first:font-medium" key={j}>{value}</td>)}
              </tr>
            ))}</tbody>
          </table>
        </div>
      ) : <p className="text-sm">No matching records.</p>}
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
        {tool && tool !== "goals" && (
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
      {tool && (preview.isError ? <p role="alert">{preview.error.message}</p> :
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
