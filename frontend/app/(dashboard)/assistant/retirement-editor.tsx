import { useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { retirementFromForm, type ReportPreview, type RetirementOptions } from "@/lib/assistant-reports";

interface EditorProps {
  options: RetirementOptions;
  onApply: (next: RetirementOptions) => void;
  disabled: boolean;
}

export function RetirementEditor({ options, onApply, disabled }: EditorProps) {
  const [open, setOpen] = useState(false);
  function preview(next: RetirementOptions) {
    onApply(next);
    setOpen(false);
  }
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" disabled={disabled}><SlidersHorizontal /> Compare plans</Button>
      </DialogTrigger>
      <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Compare retirement plans</DialogTitle>
          <DialogDescription>
            Leave fields blank to keep your current assumptions. This comparison leaves your Wealth profile unchanged.
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={event => {
          event.preventDefault();
          preview(retirementFromForm(new FormData(event.currentTarget)));
        }}>
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="grid gap-1.5">
              Retirement age
              <Input name="age" type="number" min={30} max={100} step={1}
                defaultValue={options.age} placeholder="Current plan" />
            </label>
            <label className="grid gap-1.5">
              Extra savings ($/month)
              <Input name="extra" type="number" min={0} max={1e9} step="0.01"
                defaultValue={(options.extra_monthly_cents ?? 0) / 100 || ""} placeholder="0" />
            </label>
            <label className="grid gap-1.5">
              Expected annual return (%)
              <Input name="return" type="number" min={-100} max={100} step="0.01"
                defaultValue={options.return_bps == null ? "" : options.return_bps / 100} placeholder="Current plan" />
            </label>
            <label className="grid gap-1.5">
              Annual retirement spending ($)
              <Input name="spend" type="number" min="0.01" max={1e9} step="0.01"
                defaultValue={(options.annual_spend_cents ?? 0) / 100 || ""} placeholder="Current plan" />
            </label>
          </div>
          <p className="text-sm text-muted-foreground">
            Enter returns before inflation and spending in today’s dollars. Extra savings leave payroll and employer match unchanged.
          </p>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => preview({})}>Current plan only</Button>
            <DialogClose asChild><Button type="button" variant="outline">Cancel</Button></DialogClose>
            <Button type="submit">Preview</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function RetirementComparison({ plans }: { plans: NonNullable<ReportPreview["retirement"]> }) {
  return (
    <div className="grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(min(100%,14rem),1fr))]">
      {plans.map(plan => (
        <section key={plan.label} className="space-y-1.5 rounded-lg border bg-background p-3 text-sm tabular-nums">
          <h4 className="font-medium">{plan.label} · Age {plan.age}</h4>
          <p><strong className="text-xl">{plan.projected}</strong> projected</p>
          <p className="text-muted-foreground">{plan.funded} of {plan.target} target</p>
          {plan.shortfall ? (
            <>
              <p className="font-semibold text-rose-700 dark:text-rose-300">{plan.shortfall} shortfall</p>
              {plan.required_monthly
                ? <p>Personal savings needed · {plan.required_monthly}/month total</p>
                : <p>No contribution years left at this age.</p>}
            </>
          ) : (
            <p className="font-semibold text-emerald-700 dark:text-emerald-300">
              {plan.surplus === "$0.00" ? "Target met" : plan.surplus + " above target"}
            </p>
          )}
        </section>
      ))}
    </div>
  );
}
