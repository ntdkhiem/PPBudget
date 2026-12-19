import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MessagesSquare, RefreshCw } from "lucide-react";
import { apiFetch, getStoredToken } from "@/lib/api";
import { providerNames, useAssistantSettings, type AssistantSettings, type Provider } from "@/hooks/useAssistant";
import { DashboardCard } from "@/components/dashboard-card";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

const providers = Object.keys(providerNames) as Provider[];
const setup = {
  ollama: "Set OLLAMA_BASE_URL to a local Ollama server.",
  groq: "Set GROQ_API_KEY and a supported GROQ_MODEL on the API server.",
  openai: "Set OPENAI_API_KEY on the API server.",
};

export function AssistantPreferences() {
  const { data, isError, refetch } = useAssistantSettings();
  if (isError) return <Button variant="outline" onClick={() => refetch()}>Retry assistant settings</Button>;
  if (!data) return <p role="status">Loading assistant settings…</p>;
  return (
    <DashboardCard id="assistant" className="space-y-4 text-sm scroll-mt-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="flex items-center gap-3 text-lg font-bold">
          <MessagesSquare className="size-5 text-indigo-500" /> Financial Assistant
        </h2>
        <span className="rounded-lg bg-slate-100 px-3 py-1 text-xs font-medium wrap-anywhere dark:bg-slate-800">
          {data.enabled ? `${providerNames[data.provider]} · ${data.model}` : "Disabled"}
        </span>
      </div>
      <ProviderForm key={`${data.provider}-${data.model}-${data.enabled}`} data={data} />
      <div className="space-y-2 rounded-xl bg-slate-50 p-4 dark:bg-slate-800/60">
        <strong>Monthly usage (UTC)</strong>
        <p>${(data.cost_micros / 1e6).toFixed(4)} of ${(data.limit_micros / 1e6).toFixed(2)} estimated across cloud providers</p>
        {providers.map(name => {
          const usage = data.by_provider[name];
          if (!usage) return null;
          return (
            <div key={name} className="flex flex-wrap items-baseline justify-between gap-1 border-t pt-2 text-xs tabular-nums">
              <span className="font-medium">{providerNames[name]}</span>
              <span>{usage.requests} requests · {usage.input_tokens.toLocaleString()} input tokens · {usage.output_tokens.toLocaleString()} output tokens · ${(usage.cost_micros / 1e6).toFixed(4)}</span>
            </div>
          );
        })}
        <p className="text-xs text-slate-500 dark:text-slate-400">Groq counts at paid rates even on the free tier. Local requests have no API cost.</p>
      </div>
    </DashboardCard>
  );
}

function ProviderForm({ data }: { data: AssistantSettings }) {
  const client = useQueryClient();
  const [provider, setProvider] = useState<Provider>(providers.includes(data.provider) ? data.provider : "ollama");
  const [localModel, setLocalModel] = useState(data.provider === "ollama" ? data.model : "");
  const [confirm, setConfirm] = useState(false);
  const local = provider === "ollama";
  const { configured, model: defaultModel } = data.providers[provider];
  const models = useQuery({
    queryKey: ["assistant", "ollama", "models"],
    queryFn: () => apiFetch<string[]>("/assistant/ollama/models", {}, getStoredToken()),
    enabled: local && configured,
    retry: false,
    staleTime: 0,
  });
  const installed = models.data ?? [];
  const model = local ? localModel || (installed.includes(defaultModel) ? defaultModel : installed[0] ?? defaultModel) : defaultModel;
  const changed = data.provider !== provider || data.model !== model;
  const selection = { provider, model };
  const test = useMutation({
    mutationFn: () => apiFetch("/assistant/test", {
      method: "POST", body: JSON.stringify(selection),
    }, getStoredToken()),
  });
  const change = useMutation({
    mutationFn: (enabled: boolean) => apiFetch<AssistantSettings>("/assistant/settings", {
      method: "PUT", body: JSON.stringify({ ...selection, enabled, cloud_consent: enabled && confirm }),
    }, getStoredToken()),
    onSuccess: settings => client.setQueryData(["assistant", "settings"], settings),
    onError: () => setConfirm(false),
  });
  const busy = change.isPending || test.isPending;
  const available = configured && !!model && data.limit_micros > 0;
  const name = providerNames[provider];
  const reset = () => { test.reset(); change.reset(); };

  return (
    <>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="min-w-0 space-y-1.5">
          <label htmlFor="assistant-provider" className="font-medium">Provider</label>
          <Select disabled={busy} value={provider} onValueChange={value => { reset(); setProvider(value as Provider); }}>
            <SelectTrigger id="assistant-provider" className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              {providers.map(key => <SelectItem key={key} value={key}>{providerNames[key]} · {key === "ollama" ? "Local" : "Cloud"}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>
        <div className="min-w-0 space-y-1.5">
          <label htmlFor="assistant-model" className="font-medium">Model</label>
          <div className="flex items-center gap-1">
            {local ? (
              <>
                <Select disabled={busy || !installed.length} value={model} onValueChange={value => { reset(); setLocalModel(value); }}>
                  <SelectTrigger id="assistant-model" className="min-w-0 flex-1"><SelectValue placeholder="Choose a model" /></SelectTrigger>
                  <SelectContent>
                    {model && !installed.includes(model) && <SelectItem value={model} disabled>{model}</SelectItem>}
                    {installed.map(key => <SelectItem key={key} value={key}>{key}</SelectItem>)}
                  </SelectContent>
                </Select>
                <Button variant="ghost" size="icon" aria-label="Refresh Ollama models" disabled={!configured || busy || models.isFetching}
                  onClick={() => { reset(); models.refetch(); }}>
                  <RefreshCw className={models.isFetching ? "animate-spin" : ""} />
                </Button>
              </>
            ) : <output id="assistant-model" className="flex h-9 min-w-0 items-center truncate">{model}</output>}
          </div>
        </div>
      </div>
      <div className="space-y-1 text-slate-600 dark:text-slate-300">
        <p>Each message and up to five earlier exchanges go to {local ? "your local Ollama server" : name}. Auto reports selects up to four read-only reports in your browser. You can edit or remove them before sending. Reports can include amounts, age, retirement and forecast assumptions, and category, budget, subscription or goal names. The assistant cannot change your records.</p>
        <p>PPBudget saves conversations, including figures quoted in replies, until you delete them. Report tables are excluded from chat history. Chats stay with their original provider.</p>
        {!local && <a className="underline" target="_blank" rel="noreferrer"
          href={provider === "groq" ? "https://console.groq.com/docs/your-data" : "https://developers.openai.com/api/docs/guides/your-data/"}>
          Review {name}’s data policy
        </a>}
      </div>
      {!configured && <p>{setup[provider]} Restart the API after making changes.</p>}
      {data.limit_micros === 0 && <p>The server’s monthly limit is zero. All chat requests are disabled.</p>}
      {local && configured && (
        models.isError ? <p role="alert">Cannot list models. Start Ollama on the API host and refresh.</p> :
        models.isLoading ? <p role="status">Looking for installed models…</p> :
        !installed.includes(model) && <p>Install a local chat model with <code>ollama pull {defaultModel}</code> or select an installed model, then refresh.</p>
      )}
      <div className="flex flex-wrap gap-2">
        {(!data.enabled || changed) && (
          <Button disabled={!available || busy} onClick={() => local ? change.mutate(true) : setConfirm(true)}>
            {change.isPending ? "Saving…" : data.enabled ? "Save changes" : "Enable assistant"}
          </Button>
        )}
        <Button variant="outline" disabled={!configured || !model || busy} onClick={() => test.mutate()}>
          {test.isPending ? "Testing…" : "Test connection"}
        </Button>
        {data.enabled && <Button variant="outline" disabled={busy} onClick={() => change.mutate(false)}>Disable assistant</Button>}
      </div>
      {test.isSuccess && <p role="status">{name} is reachable and lists {model}. This check sends no chat messages and does not verify quota.</p>}
      {(change.error || test.error) && <p role="alert" className="text-rose-700 dark:text-rose-300">{(change.error ?? test.error)?.message}</p>}
      <ConfirmDialog open={confirm} onOpenChange={setConfirm} title={`Use ${name} for chat?`}
        description={`PPBudget will send your messages and up to five previous exchanges from each ${name} conversation to ${name}. API charges may apply. Chats from other providers stay separate.`}
        confirmText={`Use ${name}`} onConfirm={() => change.mutate(true)} isLoading={change.isPending} />
    </>
  );
}
