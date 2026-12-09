import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import type { Transaction } from "@/lib/api";
import { formatCurrency, parseDollarsToCents } from "@/lib/utils";

export default function SharedExpenseFields({ txn }: { txn: Transaction }) {
  const [amount, setAmount] = useState((txn.amount / 100).toFixed(2));
  const [notes, setNotes] = useState(txn.notes ?? "");
  const [tracking, setTracking] = useState(Boolean(txn.awaiting_reimbursement));
  const [shares, setShares] = useState<{ name: string; dollars: string }[]>([]);
  const cents = Math.round(Number(amount) * 100);
  const eligible = cents < 0 && !txn.is_pending;
  const outstanding = eligible && tracking;
  const owed = shares.reduce((sum, share) => sum + (parseDollarsToCents(share.dollars) ?? 0), 0);
  const agreements = outstanding ? shares.map(({ name, dollars }) =>
    `${name.trim()} owes ${formatCurrency(parseDollarsToCents(dollars) ?? 0)}.`
  ) : [];

  function addPerson() {
    setTracking(true);
    setShares([...shares, { name: "", dollars: "" }]);
  }

  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="editAmount">Amount ($)</Label>
        <Input id="editAmount" name="amount" type="number" step="0.01" required value={amount}
          onChange={e => setAmount(e.target.value)} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="editNotes">Notes (Optional)</Label>
        <Textarea id="editNotes" value={notes} onChange={e => setNotes(e.target.value)} />
        <input type="hidden" name="notes" value={[notes, ...agreements].filter(Boolean).join("\n")} />
      </div>
      {outstanding !== Boolean(txn.awaiting_reimbursement) && (
        <input type="hidden" name="awaitingReimbursement" value={String(outstanding)} />
      )}
      {eligible && (
        <section aria-label="Shared expense" className="space-y-3 md:col-span-2">
          <div className="flex flex-wrap gap-2 items-center">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={tracking} onChange={e => setTracking(e.target.checked)} />
              Awaiting reimbursement
            </label>
            <Button type="button" variant="outline" onClick={addPerson}>
              {tracking ? "Add another person" : "Someone owes me"}
            </Button>
            {tracking && <Button type="button" variant="ghost" onClick={() => setTracking(false)}>Mark as settled</Button>}
          </div>
          {tracking && shares.map((share, i) => (
            <div key={i} className="flex flex-wrap items-center gap-2">
              <Input className="w-44" aria-label={`Person ${i + 1}`} placeholder="Person" required pattern=".*\S.*"
                value={share.name} onChange={e => setShares(shares.map((s, j) => j === i ? { ...s, name: e.target.value } : s))} />
              <Input className="w-36" aria-label={`Amount owed by person ${i + 1}`} placeholder="Amount owed ($)"
                type="number" step="0.01" min="0.01" max={(-cents - owed + (parseDollarsToCents(share.dollars) ?? 0)) / 100}
                required value={share.dollars} onChange={e => setShares(shares.map((s, j) => j === i ? { ...s, dollars: e.target.value } : s))} />
              <Button type="button" variant="ghost" onClick={() => setShares(shares.filter((_, j) => j !== i))}>Remove</Button>
            </div>
          ))}
          {tracking && shares.length > 0 && (
            <p className="text-sm">{owed > -cents ? "The combined shares exceed the expense." :
              txn.awaiting_reimbursement ? `Additional shares: ${formatCurrency(owed)}` :
                `Owed ${formatCurrency(owed)} · Your share ${formatCurrency(-cents - owed)}`}</p>
          )}
        </section>
      )}
      {txn.is_pending && cents < 0 && <p className="md:col-span-2 text-sm">Shared expense tracking is available once posted.</p>}
    </>
  );
}
