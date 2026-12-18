import { useQuery } from "@tanstack/react-query";
import { apiFetch, getStoredToken } from "@/lib/api";

export const providerNames = { ollama: "Ollama", groq: "Groq", openai: "OpenAI" };
export type Provider = keyof typeof providerNames;

interface Usage {
  requests: number;
  input_tokens: number;
  output_tokens: number;
  cost_micros: number;
}

export interface AssistantSettings extends Usage {
  configured: boolean;
  enabled: boolean;
  provider: Provider;
  model: string;
  providers: Record<Provider, { model: string; configured: boolean }>;
  by_provider: Partial<Record<Provider, Usage>>;
  limit_micros: number;
}

export function useAdminRole() {
  return useQuery({
    queryKey: ["settings", "role"],
    queryFn: () => apiFetch<{ is_admin: boolean }>("/settings/role", {}, getStoredToken()),
    enabled: Boolean(getStoredToken()),
    staleTime: 0,
  });
}

export function useAssistantSettings() {
  return useQuery({
    queryKey: ["assistant", "settings"],
    queryFn: () => apiFetch<AssistantSettings>("/assistant/settings", {}, getStoredToken()),
    staleTime: 0,
  });
}
