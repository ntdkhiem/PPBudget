import { useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { savingsFromForm, type SavingsOptions } from "@/lib/assistant-reports";
import { formatDate } from "@/lib/utils";
import { useGoals } from "../wealth/_components/wealth-data";

interface EditorProps {
  options: SavingsOptions;
  onApply: (next: SavingsOptions) => void;
  disabled: boolean;
}

export function SavingsEditor({ options, onApply, disabled }: EditorProps) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" disabled={disabled}><SlidersHorizontal /> Edit plan</Button>
      </DialogTrigger>
      <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Budget & savings plan</DialogTitle>
          <DialogDescription>Try changes to monthly Wants spending. Previewing a plan leaves budgets and goals unchanged.</DialogDescription>
        </DialogHeader>
        <SavingsForm options={options} onApply={next => { onApply(next); setOpen(false); }} />
      </DialogContent>
    </Dialog>
  );
}

function SavingsForm({ options, onApply }: Omit<EditorProps, "disabled">) {
  const [mode, setMode] = useState(options.goal_id ? "goal" : options.target_cents ? "amount" : "over");
  return (
    <form className="min-w-0 space-y-4" onSubmit={event => {
      event.preventDefault();
      onApply(savingsFromForm(new FormData(event.currentTarget)));
    }}>
      <label className="grid gap-1.5">
        Savings strategy
        <select name="mode" value={mode} onChange={e => setMode(e.target.value)} className="h-9 rounded-lg border bg-background px-2">
          <option value="over">Bring spending back to budget</option>
          <option value="amount">Free up a monthly amount</option>
          <option value="goal">Fund a saved goal</option>
        </select>
      </label>
      {mode === "amount" && (
        <label className="grid gap-1.5">
          Monthly spending reduction ($)
          <Input name="amount" type="number" min="0.01" max={1e9} step="0.01" required
            defaultValue={options.target_cents ? options.target_cents / 100 : ""} placeholder="100" />
        </label>
      )}
      {mode === "goal" && <GoalChoice selected={options.goal_id} />}
      <label className="grid gap-1.5">
        Maximum cut per category (%)
        <Input name="limit" type="number" required min={1} max={100} step={1} defaultValue={options.max_cut_percent} />
        <span className="text-xs text-muted-foreground">Applies to average spending after linked subscription payments are set aside.</span>
      </label>
      <DialogFooter>
        <DialogClose asChild><Button type="button" variant="outline">Cancel</Button></DialogClose>
        <Button type="submit">Preview plan</Button>
      </DialogFooter>
    </form>
  );
}

function GoalChoice({ selected }: { selected?: string }) {
  const goals = useGoals();
  const current = new Date().toISOString().slice(0, 7);
  const available = goals.data?.filter(g => g.target_date && g.target_date.slice(0, 7) > current);
  return (
    <div className="min-w-0 space-y-2">
      {goals.isError && <Button type="button" variant="outline" onClick={() => goals.refetch()}>Retry loading goals</Button>}
      <label className="grid min-w-0 gap-1.5">
        Savings goal
        <select name="goal" required defaultValue={selected ?? ""} key={available ? "loaded" : "loading"}
          className="h-9 min-w-0 rounded-lg border bg-background px-2">
          <option value="">{goals.isLoading ? "Loading goals…" : "Choose a goal"}</option>
          {available?.map(g => (
            <option key={g.id} value={g.id}>{g.name} · {formatDate(g.target_date!)}</option>
          ))}
        </select>
        <span className="text-xs text-muted-foreground">
          {available?.length === 0 ? "Set a goal in Wealth with a target date after this month." :
            "This preview gives one goal all available monthly surplus, starting next month. Your goal order stays unchanged."}
        </span>
      </label>
    </div>
  );
}
