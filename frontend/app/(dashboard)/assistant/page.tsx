"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUp, MessagesSquare, Plus, Trash2 } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Textarea } from "@/components/ui/textarea";
import { providerNames, type Provider, useAdminRole, useAssistantSettings } from "@/hooks/useAssistant";
import { apiFetch, getStoredToken } from "@/lib/api";
import { cn } from "@/lib/utils";
import { ReportPicker, ReportTable, useReportAttachment } from "./report-picker";

interface Conversation { id: string; title: string; provider: Provider }
interface Message { role: "user" | "assistant"; content: string; source?: string }
interface Reply { conversation_id: string; reply: string }

const examples = [
  ["retirement", "Am I on track for retirement at my target age?"],
  ["optimize", "Where could I cut back to save more each month?"],
  ["forecast", "How will my cash change over the next six months?"],
  ["spending", "Where did my spending change most this month?"],
  ["budget", "Which budgets am I over, and by how much?"],
  ["purchase", "Can I afford a $5,000 vacation in six months?"],
] as const;

export default function AssistantPage() {
  const role = useAdminRole();
  if (role.isLoading) return <p role="status">Checking access…</p>;
  if (role.isError) return <Button onClick={() => role.refetch()}>Retry access check</Button>;
  if (!role.data?.is_admin) return <p>Financial Assistant is available to administrators only.</p>;
  return <Chat />;
}

function Chat() {
  const client = useQueryClient();
  const [id, setId] = useState("");
  const [draft, setDraft] = useState("");
  const [draftProvider, setDraftProvider] = useState<Provider>();
  const [deleting, setDeleting] = useState<Conversation | null>(null);
  const log = useRef<HTMLDivElement>(null);
  const preview = useRef<HTMLDivElement>(null);
  const composer = useRef<HTMLTextAreaElement>(null);
  const settings = useAssistantSettings();
  const conversations = useQuery({
    queryKey: ["assistant", "conversations"],
    queryFn: () => apiFetch<Conversation[]>("/assistant/conversations", {}, getStoredToken()),
    staleTime: 0,
  });
  const history = useQuery({
    queryKey: ["assistant", "messages", id],
    queryFn: () => apiFetch<Message[]>(`/assistant/conversations/${id}`, {}, getStoredToken()),
    enabled: Boolean(id),
    staleTime: 0,
  });
  const prefs = settings.data;
  const thread = conversations.data?.find(item => item.id === id);
  const differentProvider = thread && thread.provider !== prefs?.provider;
  const draftChanged = draft && draftProvider !== prefs?.provider;
  const ready = prefs?.enabled && prefs.configured && prefs.limit_micros > 0;
  const attachment = useReportAttachment(draft, ready && !differentProvider && !draftChanged ? prefs.provider : undefined);
  const activeReport = attachment.active?.report;
  const send = useMutation({
    mutationFn: (message: string) => apiFetch<Reply>("/assistant/chat", {
      method: "POST", body: JSON.stringify({
        conversation_id: id, message, provider: prefs?.provider, model: prefs?.model, reports: attachment.payload,
      }),
    }, getStoredToken()),
    onSuccess: (response, message) => {
      client.setQueryData(["assistant", "messages", response.conversation_id], [
        ...(history.data ?? []), { role: "user", content: message }, { role: "assistant", content: response.reply, source: attachment.source },
      ]);
      attachment.reset();
      setId(response.conversation_id);
      setDraft("");
    },
    onSettled: () => {
      client.invalidateQueries({ queryKey: ["assistant", "settings"] });
      client.invalidateQueries({ queryKey: ["assistant", "conversations"] });
    },
  });
  const remove = useMutation({
    mutationFn: (key: string) => apiFetch(`/assistant/conversations/${key}`, { method: "DELETE" }, getStoredToken()),
    onSuccess: (_, key) => {
      if (id === key) {
        attachment.reset();
        setId("");
        setDraft("");
      }
      client.removeQueries({ queryKey: ["assistant", "messages", key] });
      client.invalidateQueries({ queryKey: ["assistant", "conversations"] });
      setDeleting(null);
    },
  });
  useEffect(() => {
    if (!log.current) return;
    if (preview.current) log.current.scrollTop = preview.current.offsetTop - 16;
    else log.current.scrollTop = id || send.isPending ? log.current.scrollHeight : 0;
  }, [id, history.data, send.isPending, activeReport]);

  const busy = send.isPending || remove.isPending;
  const canSend = ready && attachment.ready && !busy && !draftChanged && !differentProvider &&
    (!id || (thread && history.isSuccess)) && draft.trim().length > 0;

  function edit(text: string) {
    if (!draft) setDraftProvider(prefs?.provider);
    attachment.editDraft();
    setDraft(text);
  }

  function select(key: string) {
    attachment.reset();
    setId(key);
    setDraft("");
    send.reset();
  }

  return (
    <div className="mx-auto max-w-6xl">
      <PageHeader title="Financial Assistant" description="Ask a question and review the read-only reports PPBudget selects for you." />
      <div className="grid overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm md:grid-cols-[14rem_minmax(0,1fr)] dark:border-slate-800 dark:bg-slate-900">
        <aside className="min-w-0 space-y-3 border-b bg-slate-50 p-4 md:border-r md:border-b-0 dark:bg-slate-950/40">
          <Button variant="outline" className="w-full" disabled={busy} onClick={() => select("")}><Plus /> New chat</Button>
          <h2 className="text-xs font-semibold uppercase tracking-wide text-slate-500">Conversations</h2>
          <div className="max-h-32 space-y-1 overflow-y-auto md:max-h-[55vh]">
            {conversations.isError && <Button variant="outline" onClick={() => conversations.refetch()}>Retry history</Button>}
            {conversations.data?.length === 0 && <p className="text-sm text-slate-500">No saved chats yet.</p>}
            {conversations.data?.map(item => (
              <div key={item.id} className={cn("flex items-center rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800",
                id === item.id && "bg-indigo-100 text-indigo-800 dark:bg-indigo-950 dark:text-indigo-200")}>
                <button className="min-w-0 flex-1 cursor-pointer truncate p-2 text-left text-sm" title={item.title}
                  aria-pressed={id === item.id} disabled={busy} onClick={() => select(item.id)}>
                  {item.title}
                  <span className="block text-xs text-slate-500 dark:text-slate-400">{providerNames[item.provider]}</span>
                </button>
                <Button variant="ghost" size="icon-sm" aria-label={`Delete ${item.title}`} disabled={busy}
                  onClick={() => setDeleting(item)}><Trash2 className="size-4" /></Button>
              </div>
            ))}
          </div>
        </aside>
        <section className="flex h-[65dvh] min-h-[30rem] min-w-0 flex-col md:h-[72dvh]">
          <div ref={log} role="log" aria-label="Chat messages" className="relative min-h-0 flex-1 space-y-5 overflow-y-auto p-5 sm:p-8">
            {!id && !send.isPending && !attachment.items.length && (
              <div className="mx-auto flex min-h-full max-w-xl flex-col items-center justify-center gap-4 text-center">
                <MessagesSquare className="size-9 text-indigo-500" />
                <h2 className="text-xl font-semibold">What would you like to work through?</h2>
                <p className="text-sm text-slate-500 dark:text-slate-400">Type a question or choose one below. PPBudget can prepare up to four reports. Nothing goes to the assistant until you send.</p>
                {ready && (
                  <div className="grid w-full gap-2 sm:grid-cols-2">
                    {examples.map(([tool, example]) => (
                      <Button key={tool} variant="outline" className="h-auto w-full whitespace-normal py-3"
                        onClick={() => { edit(example); composer.current?.focus(); }}>{example}</Button>
                    ))}
                  </div>
                )}
              </div>
            )}
            {history.isLoading && <p>Loading conversation…</p>}
            {history.isError && <Button variant="outline" onClick={() => history.refetch()}>Retry conversation</Button>}
            {history.data?.map((message, index) => (
              <ChatMessage key={index} {...message} />
            ))}
            {ready && !differentProvider && activeReport && !send.isPending && (
              <div ref={preview}><ReportTable report={activeReport} /></div>
            )}
            {send.isPending && (
              <>
                <ChatMessage role="user" content={send.variables} />
                <p role="status" className="text-sm text-slate-500">
                  {prefs?.provider === "ollama"
                    ? "Waiting for Ollama… The first reply can take a minute or more while the model loads."
                    : "Preparing a reply…"}
                </p>
              </>
            )}
          </div>
          <div className="max-h-[85%] space-y-2 overflow-y-auto border-t p-4 text-sm">
            {send.isError && (
              <p role="alert" className="text-rose-700 dark:text-rose-300">{send.error.message}</p>
            )}
            {settings.isError ? <Button onClick={() => settings.refetch()}>Retry settings</Button> :
              settings.isLoading ? <p>Loading preferences…</p> : differentProvider ? (
                <p>This chat stays with {providerNames[thread.provider]}. Switch back in Settings to continue or start a new chat.</p>
              ) : ready ? (
                <>
                <ReportPicker attachment={attachment} disabled={busy} />
                <form className="flex items-end gap-2" onSubmit={event => {
                  event.preventDefault();
                  if (canSend) send.mutate(draft.trim());
                }}>
                  <Textarea ref={composer} value={draft} aria-label="Message" placeholder="Ask a question…"
                    className="max-h-40 min-h-12 resize-none overflow-y-auto" disabled={busy} maxLength={8000}
                    onChange={event => edit(event.target.value)}
                    onKeyDown={event => {
                      if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                        event.preventDefault();
                        event.currentTarget.form?.requestSubmit();
                      }
                    }} />
                  <Button size="icon-lg" type="submit" disabled={!canSend} aria-label="Send message"><ArrowUp /></Button>
                </form>
                </>
              ) : <p>Open Settings to connect and enable the assistant.</p>}
            {draftChanged && ready && <p role="alert">The provider changed while you were typing. Clear the draft or switch back before sending.</p>}
            <div className="flex flex-wrap justify-between gap-2 text-xs text-slate-500 dark:text-slate-400">
              <span className="wrap-anywhere">{ready && `${providerNames[prefs.provider]} · ${prefs.model} · ${prefs.provider === "ollama" ? "Local" : "Cloud"} · Leave out passwords and account numbers.`}</span>
              <Link className="text-indigo-600 underline dark:text-indigo-300" href="/settings#assistant">Settings & usage</Link>
            </div>
          </div>
        </section>
      </div>
      <ConfirmDialog open={Boolean(deleting)} onOpenChange={open => { if (!open) setDeleting(null); }}
        title="Delete conversation?" description="This permanently removes the chat and its messages from PPBudget. Monthly usage is retained."
        confirmText="Delete" isDestructive isLoading={remove.isPending}
        onConfirm={() => { if (deleting) remove.mutate(deleting.id); }} />
    </div>
  );
}

function ChatMessage({ role, content, source }: Message) {
  return (
    <div className={cn("w-fit max-w-full whitespace-pre-wrap wrap-anywhere text-sm leading-6",
      role === "user" && "ml-auto max-w-[90%] rounded-2xl bg-indigo-600 px-4 py-3 text-white")}>
      <span className="sr-only">{role === "user" ? "You" : "Assistant"} </span>
      {content}
      {source && <p className="mt-2 border-t pt-2 text-xs font-medium text-slate-500 dark:text-slate-400">Source · {source}</p>}
    </div>
  );
}
