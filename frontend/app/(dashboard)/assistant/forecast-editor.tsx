import { useState } from "react";
import { Plus, SlidersHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { forecastFromForm, type CashScenario, type ForecastOptions } from "@/lib/assistant-reports";

interface EditorProps {
  options: ForecastOptions;
  onApply: (options: ForecastOptions) => void;
  disabled: boolean;
}

export function ForecastEditor({ options, onApply, disabled }: EditorProps) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" disabled={disabled}><SlidersHorizontal /> Edit forecast</Button>
      </DialogTrigger>
      <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Edit cash forecast</DialogTitle>
          <DialogDescription>Compare up to two options with your baseline. Previewing changes leaves your records untouched.</DialogDescription>
        </DialogHeader>
        <ForecastForm options={options} onApply={next => { onApply(next); setOpen(false); }} />
      </DialogContent>
    </Dialog>
  );
}

function Amount({ name, label, value, placeholder = "0", signed = true }: {
  name: string; label: string; value?: number; placeholder?: string; signed?: boolean;
}) {
  return (
    <label className="grid min-w-0 gap-1">
      {label}
      <Input name={name} type="number" step="0.01" min={signed ? -1e9 : 0} max={1e9}
        defaultValue={value === undefined ? "" : value / 100} placeholder={placeholder} />
    </label>
  );
}

function ForecastForm({ options, onApply }: Omit<EditorProps, "disabled">) {
  const [months, setMonths] = useState(options.months);
  const [plans, setPlans] = useState(() => options.scenarios.map((scenario, key) => ({ key, scenario })));
  const [nextKey, setNextKey] = useState(plans.length);

  function addOption() {
    const scenario: CashScenario = { income_delta_cents: 0, spending_delta_cents: 0, purchase_cents: 0, purchase_month: 0 };
    setPlans([...plans, { key: nextKey, scenario }]);
    setNextKey(nextKey + 1);
  }

  return (
    <form className="space-y-4" onSubmit={event => {
      event.preventDefault();
      onApply(forecastFromForm(new FormData(event.currentTarget), months, plans.map(plan => plan.key)));
    }}>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="grid gap-1">
          Forecast length
          <select className="h-9 rounded-lg border bg-background px-2" value={months} onChange={e => setMonths(Number(e.target.value))}>
            {[3, 6, 12].map(n => <option key={n} value={n}>{n} months</option>)}
          </select>
        </label>
        <Amount name="opening" value={options.opening_cents} label="Starting cash ($)" placeholder="Checking + savings" />
      </div>
      <p className="text-sm text-muted-foreground">Monthly changes start in month 1. Use a negative amount to reduce income or spending. Each option starts from the same baseline.</p>
      {plans.map(({ key, scenario }, i) => (
        <fieldset key={key} className="grid min-w-0 grid-cols-2 gap-3 rounded-xl border p-3">
          <legend className="px-1 font-semibold">Option {i ? "B" : "A"}</legend>
          <Amount label="Income change ($/mo)" name={"income" + key} value={scenario.income_delta_cents || undefined} />
          <Amount label="Spending change ($/mo)" name={"spending" + key} value={scenario.spending_delta_cents || undefined} />
          <Amount label="One-time cost ($)" name={"purchase" + key} value={scenario.purchase_cents || undefined} signed={false} />
          <label className="grid gap-1">
            Purchase month
            <Input type="number" name={"when" + key} min={1} max={months} step={1}
              required defaultValue={scenario.purchase_month || 1} />
          </label>
          <Button type="button" className="col-span-2 justify-self-end" variant="ghost" size="sm"
            onClick={() => setPlans(plans.filter(p => p.key !== key))}>Remove option {i ? "B" : "A"}</Button>
        </fieldset>
      ))}
      {plans.length < 2 && <Button variant="outline" type="button" onClick={addOption}><Plus /> Add scenario</Button>}
      <DialogFooter>
        <DialogClose asChild><Button type="button" variant="outline">Cancel</Button></DialogClose>
        <Button type="submit">Preview forecast</Button>
      </DialogFooter>
    </form>
  );
}
