import type { ReactNode } from "react";
import { formatCurrency } from "@/lib/utils";
import { Skeleton } from "@/components/ui/skeleton";
import { BudgetCardSkeleton } from "./budget-card";

interface BucketColumnProps {
  label: string;
  /** Sum of the column's limits, in cents. */
  totalLimit: number;
  totalSpent: number;
  /** 0 when no paycheck is set, which leaves the share blank. */
  paycheckCents: number;
  isLoading: boolean;
  children: ReactNode;
  isEmpty: boolean;
}

export function BucketColumn({
  label, totalLimit, totalSpent, paycheckCents, isLoading, children, isEmpty,
}: BucketColumnProps) {
  const overBudget = totalSpent > totalLimit;
  function paycheckShare(amount: number) {
    return paycheckCents > 0 ? ` (${Math.round(amount / paycheckCents * 100)}%)` : "";
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="bg-slate-50 dark:bg-slate-800/40 p-4 rounded-xl border border-slate-200 dark:border-slate-800/60">
        <h2 className="text-lg font-bold text-slate-800 dark:text-slate-100">{label}</h2>
        <div className="mt-2">
          {isLoading ? (
            <div className="grid grid-cols-2 gap-2">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </div>
          ) : (
            <dl className="grid grid-cols-2 gap-2 text-sm tabular-nums">
              <div>
                <dt className="text-[10px] font-bold text-slate-400 uppercase tracking-wider mb-0.5">Actual</dt>
                <dd className={overBudget ? "font-semibold text-red-600 dark:text-red-400" : "font-semibold"}>
                  {formatCurrency(totalSpent)}{paycheckShare(totalSpent)}
                  {overBudget && <span className="sr-only"> over budget</span>}
                </dd>
              </div>
              <div className="text-right">
                <dt className="text-[10px] font-bold text-slate-400 uppercase tracking-wider mb-0.5">Allocated</dt>
                <dd className="font-semibold">{formatCurrency(totalLimit)}{paycheckShare(totalLimit)}</dd>
              </div>
            </dl>
          )}
        </div>
      </div>
      {isLoading ? (
        <>
          <BudgetCardSkeleton />
          <BudgetCardSkeleton />
        </>
      ) : isEmpty ? (
        <p className="text-center text-sm text-slate-400 py-4">No {label} budgeted.</p>
      ) : (
        children
      )}
    </div>
  );
}
