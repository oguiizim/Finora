import {
  centsToDecimalInput,
  formatCurrencyFromCents,
  parseCurrencyInputToCents,
} from "#/lib/formatters/index.ts";

export function CreditAmountField({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const cents = parseCurrencyInputToCents(value);
  return (
    <div className="rounded-2xl border border-slate-200 bg-slate-100/70 p-4 dark:border-zinc-800 dark:bg-zinc-900/90">
      <div className="mb-1 flex items-center justify-between">
        <label
          htmlFor="credit-amount"
          className="text-xs font-medium text-slate-500 dark:text-zinc-400"
        >
          {label}
        </label>
        <span className="text-xs font-mono-tabular text-slate-500 dark:text-zinc-400">
          {formatCurrencyFromCents(cents)}
        </span>
      </div>
      <div className="flex items-baseline gap-2">
        <span className="text-xl font-bold font-mono-tabular text-red-600 dark:text-red-400">
          R$
        </span>
        <input
          id="credit-amount"
          required
          inputMode="decimal"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder="0,00"
          className="credit-amount-input w-full bg-transparent text-3xl font-bold font-mono-tabular text-slate-900 placeholder:text-slate-300 focus:outline-none dark:text-white dark:placeholder:text-zinc-700"
        />
      </div>
      <div className="mt-3 flex items-center gap-1.5 overflow-x-auto border-t border-slate-200/70 pt-2.5 dark:border-zinc-800/80">
        {[1500, 5000, 10000].map((n) => (
          <button
            key={n}
            type="button"
            onClick={() => onChange(centsToDecimalInput(cents + n))}
            className="rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-mono-tabular font-medium text-slate-700 hover:border-emerald-500 dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-300 dark:hover:border-amber-400/60"
          >
            +R$ {n / 100}
          </button>
        ))}
        {value && (
          <button
            type="button"
            onClick={() => onChange("")}
            className="ml-auto px-2 py-1 text-xs text-slate-500"
          >
            Limpar
          </button>
        )}
      </div>
    </div>
  );
}
