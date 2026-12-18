import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { UserPlus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DashboardCard } from "@/components/dashboard-card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

interface Invitation {
  id: string;
  email: string;
  expires_at: string;
  status: "Pending" | "Accepted" | "Expired" | "Revoked";
}

type Action = { type: "send"; email: string } | { type: "resend" | "revoke"; id: string };

export function UserInvitations({ token }: { token: string }) {
  const [email, setEmail] = useState("");
  const client = useQueryClient();
  const role = useQuery({
    queryKey: ["settings", "role"],
    queryFn: () => apiFetch<{ is_admin: boolean }>("/settings/role", {}, token),
    staleTime: 0,
  });
  const list = useQuery({
    queryKey: ["admin", "invitations"],
    queryFn: () => apiFetch<Invitation[]>("/admin/invitations", {}, token),
    enabled: role.data?.is_admin === true,
    staleTime: 0,
  });
  const action = useMutation({
    mutationFn: (request: Action) => {
      const path = "/admin/invitations";
      if (request.type === "send") {
        return apiFetch(path, { method: "POST", body: JSON.stringify({ email: request.email }) }, token);
      }
      if (request.type === "resend") {
        return apiFetch(`${path}/${request.id}/resend`, { method: "POST" }, token);
      }
      return apiFetch(`${path}/${request.id}`, { method: "DELETE" }, token);
    },
    onSuccess: (_, request) => {
      if (request.type === "send") setEmail("");
      toast.success(request.type === "revoke" ? "Invitation revoked" : "Invitation sent");
    },
    onSettled: () => client.invalidateQueries({ queryKey: ["admin", "invitations"] }),
  });

  if (!role.data?.is_admin || role.isError) return null;

  return (
    <DashboardCard className="space-y-5">
      <div className="flex items-center gap-3">
        <UserPlus className="size-5 text-indigo-500" />
        <h2 className="text-lg font-bold">User Invitations</h2>
      </div>
      <form className="flex flex-wrap gap-3" onSubmit={event => {
        event.preventDefault();
        if (!action.isPending) action.mutate({ type: "send", email: email.trim() });
      }}>
        <Input type="email" aria-label="Invitee email address" placeholder="Email address" required
          maxLength={255} className="min-w-48 flex-1" value={email} disabled={action.isPending}
          onChange={event => setEmail(event.target.value)} />
        <Button type="submit" disabled={action.isPending}>Send invite</Button>
      </form>
      <p className="text-sm text-slate-500 dark:text-slate-400">
        Links work once and expire after seven days. Resending replaces the previous link.
      </p>
      {list.isLoading && <p role="status">Loading invitations…</p>}
      {list.isError && <Button variant="outline" onClick={() => list.refetch()}>Retry loading invitations</Button>}
      <ul className="divide-y">
        {list.data?.map(invite => {
          const pending = invite.status === "Pending";
          const renewable = pending || invite.status === "Expired";
          return (
            <li key={invite.id} className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
              <div className="min-w-0">
                <p className="font-medium break-all">{invite.email}</p>
                <p className="text-slate-500 dark:text-slate-400">
                  {invite.status}
                  {pending && ` · Expires ${new Date(invite.expires_at).toLocaleDateString()}`}
                </p>
              </div>
              {renewable && (
                <div className="flex gap-2">
                  <Button size="sm" variant="outline" disabled={action.isPending}
                    onClick={() => action.mutate({ type: "resend", id: invite.id })}>Resend</Button>
                  <Button size="sm" variant="ghost" className="text-rose-600 dark:text-rose-400" disabled={action.isPending}
                    onClick={() => action.mutate({ type: "revoke", id: invite.id })}>Revoke</Button>
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </DashboardCard>
  );
}
