import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Check, LoaderCircle } from "lucide-react";
import {
  listPendingRecurring,
  listCardBillingErrors,
  listRecurring,
  payRecurring,
  type PendingOccurrence,
} from "#/domains/recurring/api.ts";
import { listCards, listInvoices } from "#/domains/credit/api.ts";
import { selectDashboardInvoices } from "#/domains/credit/dashboard-invoices.ts";
import { listCategories } from "#/domains/categories/queries.ts";
import {
  formatCurrencyFromCents,
  formatDateBR,
} from "#/lib/formatters/index.ts";

export function RecurringExpensesCard({ mode = "all" }: { mode?: "all" | "card" | "noncard" }) {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<PendingOccurrence | null>(null);
  const [categoryId, setCategoryId] = useState("");
  const {
    data: pendingItems = [],
    isLoading,
    isError,
    refetch,
  } = useQuery({
    queryKey: ["recurring-expenses", "pending"],
    queryFn: listPendingRecurring,
  });
  const { data: categories = [], isError: categoriesError } = useQuery({
    queryKey: ["categories"],
    queryFn: () => listCategories(),
    enabled: !!selected,
  });
  const { data: recurring = [], isLoading: recurringLoading, isError: recurringError } = useQuery({queryKey:["recurring-expenses"],queryFn:listRecurring});
  const pay = useMutation({
    mutationFn: ({
      item,
      category,
    }: {
      item: PendingOccurrence;
      category?: string;
    }) => payRecurring(item, category),
    onSuccess: async () => {
      setSelected(null);
      setCategoryId("");
      await Promise.all(
        ["recurring-expenses", "transactions", "dashboard", "categories", "credit", "cards"].map(
          (key) => queryClient.invalidateQueries({ queryKey: [key] }),
        ),
      );
    },
    onError: () => {
      queryClient.invalidateQueries({
        queryKey: ["recurring-expenses", "pending"],
      });
    },
  });
  const items = pendingItems.filter(item => {
    const isCard = !!recurring.find(r => r.id === String(item.id))?.card_id;
    return mode === "all" || (mode === "card" ? isCard : !isCard);
  });
  const total = items.reduce((sum, item) => sum + item.amount, 0);
  return (
    <section className="flex flex-col rounded-2xl border border-slate-200 bg-white dark:border-zinc-800 dark:bg-[#12141a] lg:h-full">
      <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-zinc-800">
        <div>
          <h2 className="font-bold">{mode === "card" ? "Recorrentes no cartão" : "Gastos recorrentes"}</h2>
          <p className="mt-0.5 text-xs text-slate-500 dark:text-zinc-400">
            Pendentes neste mês
          </p>
        </div>
        <Link
          to="/recorrentes"
          className="text-xs font-semibold text-emerald-700 dark:text-amber-300"
        >
          Gerenciar
        </Link>
      </div>
      {pay.isError && (
        <p
          role="alert"
          className="px-5 pt-3 text-sm text-red-600 dark:text-red-400"
        >
          {pay.error instanceof Error
            ? pay.error.message
            : "Não foi possível contabilizar o gasto."}
        </p>
      )}
      <div className="overflow-x-auto lg:flex-1">
        <table className="w-full table-fixed text-sm">
          <colgroup><col /><col className="w-28" /><col className="w-14" /></colgroup>
          <thead className="text-left text-xs text-slate-500 dark:text-zinc-400">
            <tr>
              <th className="px-5 py-3 font-medium">Gasto</th>
              <th className="px-5 py-3 text-right font-medium">Custo</th>
              <th className="px-5 py-3">
                <span className="sr-only">Ação</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {(isLoading || (mode !== "all" && recurringLoading)) ? (
              <tr>
                <td
                  colSpan={3}
                  className="px-5 py-5 text-center text-slate-500"
                >
                  Carregando...
                </td>
              </tr>
            ) : (isError || (mode !== "all" && recurringError)) ? (
              <tr>
                <td colSpan={3} className="px-5 py-5 text-center text-red-600">
                  Não foi possível carregar os gastos.{" "}
                  <button
                    onClick={() => refetch()}
                    className="font-semibold underline"
                  >
                    Tentar novamente
                  </button>
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td
                  colSpan={3}
                  className="px-5 py-5 text-center text-slate-500"
                >
                  Nenhum gasto recorrente pendente neste mês.
                </td>
              </tr>
            ) : (
              items.map((item) => (
                <tr
                  key={`${item.id}-${item.date}`}
                  className="border-t border-slate-100 dark:border-zinc-800"
                >
                  <td className="px-5 py-3.5 font-medium">
                    {item.name}
                    {item.installments && item.installment_number && (
                      <span className="ml-2 font-mono-tabular text-xs text-slate-500 dark:text-zinc-400">
                        {item.installment_number}/{item.installments}
                      </span>
                    )}
                    <span className="mt-0.5 block text-xs font-normal text-slate-500 dark:text-zinc-400">
                      Vencimento:{" "}
                      <span className="font-mono-tabular">
                        {formatDateBR(item.date)}
                      </span>
                      {recurring.find(r=>r.id===String(item.id))?.card_id && " · Cartão de crédito"}
                    </span>
                  </td>
                  <td className="px-5 py-3.5 text-right font-mono-tabular">
                    {formatCurrencyFromCents(item.amount)}
                  </td>
                  <td className="px-2 py-3.5 text-right">
                    <button
                      type="button"
                      disabled={pay.isPending}
                      aria-label={`Contabilizar ${item.name} com vencimento em ${formatDateBR(item.date)}`}
                      title="Contabilizar gasto"
                      onClick={() => {
                        pay.reset();
                        if (item.category_id || recurring.find(r=>r.id===String(item.id))?.card_id) pay.mutate({ item });
                        else {
                          setCategoryId("");
                          setSelected(item);
                        }
                      }}
                      className="inline-flex size-9 items-center justify-center rounded-xl text-emerald-700 hover:bg-emerald-50 disabled:opacity-50 dark:text-amber-300 dark:hover:bg-zinc-800"
                    >
                      {pay.isPending &&
                      pay.variables?.item.id === item.id &&
                      pay.variables.item.date === item.date ? (
                        <LoaderCircle
                          className="size-4 animate-spin"
                          aria-label="Contabilizando"
                        />
                      ) : (
                        <Check className="size-4" />
                      )}
                    </button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full table-fixed text-sm">
          <colgroup><col /><col className="w-28" /><col className="w-14" /></colgroup>
          <tfoot>
            <tr className="border-t border-slate-200 font-bold dark:border-zinc-700">
              <td className="px-5 py-4">Total</td>
              <td className="px-5 py-4 text-right tabular-nums">
                {formatCurrencyFromCents(total)}
              </td>
              <td />
            </tr>
          </tfoot>
        </table>
      </div>
      {selected && (
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="payment-title"
          className="fixed inset-0 z-50 flex items-end justify-center bg-black/60 p-0 backdrop-blur-xs sm:items-center sm:p-4"
        >
          <div className="relative w-full space-y-4 rounded-t-3xl border-t border-slate-200 bg-white p-5 shadow-2xl dark:border-zinc-800 dark:bg-[#12141a] sm:max-w-lg sm:rounded-2xl sm:border sm:p-6">
            <h2 id="payment-title" className="text-lg font-bold">
              Contabilizar {selected.name}
            </h2>
            <p className="text-sm text-slate-500 dark:text-zinc-400">
              Selecione uma categoria para este lançamento.
            </p>
            <label className="block text-xs font-medium">
              Categoria
              <select
                value={categoryId}
                onChange={(e) => setCategoryId(e.target.value)}
                className="mt-1.5 min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3.5 text-sm dark:border-zinc-800 dark:bg-zinc-900"
              >
                <option value="">Selecione uma categoria</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
            {categoriesError && (
              <p role="alert" className="text-sm text-red-600">
                Não foi possível carregar as categorias.
              </p>
            )}
            {pay.isError && (
              <p role="alert" className="text-sm text-red-600">
                {pay.error instanceof Error
                  ? pay.error.message
                  : "Não foi possível contabilizar o gasto."}
              </p>
            )}
            <div className="flex flex-col-reverse gap-3 sm:flex-row">
              <button
                type="button"
                disabled={pay.isPending}
                onClick={() => setSelected(null)}
                className="min-h-12 rounded-xl border border-slate-200 px-4 text-sm font-medium dark:border-zinc-800"
              >
                Cancelar
              </button>
              <button
                type="button"
                disabled={!categoryId || pay.isPending}
                onClick={() =>
                  pay.mutate({ item: selected, category: categoryId })
                }
                className="min-h-12 flex-1 rounded-xl bg-emerald-600 px-5 text-sm font-semibold text-white disabled:opacity-50 dark:bg-amber-400 dark:text-zinc-950"
              >
                {pay.isPending ? "Contabilizando..." : "Contabilizar"}
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}


function CardBillingWarnings() {
  const client = useQueryClient();
  const warnings = useQuery({ queryKey: ["recurring-expenses", "card-errors"], queryFn: async () => { const result = await listCardBillingErrors(); await client.invalidateQueries({ queryKey: ["credit", "dashboard-invoices"] }); return result; }, refetchInterval: 60_000 });
  if (warnings.isError) return <p role="alert" className="rounded-xl bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">Não foi possível verificar os avisos de cobrança automática. <button type="button" className="underline" onClick={() => warnings.refetch()}>Tentar novamente</button></p>;
  if (!warnings.data?.length) return null;
  return <div role="alert" className="rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900 dark:border-amber-500/30 dark:bg-amber-400/10 dark:text-amber-200"><p className="font-semibold">Cobranças não lançadas no cartão</p><ul className="mt-2 space-y-1">{warnings.data.map(w => <li key={`${w.id}-${w.date}`}>{w.name} · {formatDateBR(w.date)} — {w.message}</li>)}</ul><Link to="/cartoes" className="mt-2 inline-block font-semibold underline">Ver cartões</Link></div>;
}

export function DashboardObligations() {
  const invoices = useQuery({
    queryKey: ["credit", "dashboard-invoices"],
    refetchInterval: 60_000,
    queryFn: async () => {
      const cards = await listCards();
      const groups = await Promise.all(cards.map(async card => ({ card, invoices: await listInvoices(card.id) })));
      return selectDashboardInvoices(groups);
    },
  });
  if (invoices.isError) return <div className="space-y-2"><CardBillingWarnings /><p role="alert" className="text-sm text-red-600">Não foi possível carregar as faturas. <button className="underline" onClick={() => invoices.refetch()}>Tentar novamente</button></p><RecurringExpensesCard mode="noncard" /></div>;
  if (!invoices.data?.length) return <div className="space-y-4"><CardBillingWarnings /><RecurringExpensesCard mode="noncard" /></div>;
  return <div className="space-y-4"><CardBillingWarnings /><div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2 lg:items-stretch">
    <RecurringExpensesCard mode="noncard" />
    <div className="space-y-4 lg:h-full">
      <section className="rounded-2xl border border-slate-200 bg-white dark:border-zinc-800 dark:bg-[#12141a] lg:h-full">
        <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-zinc-800"><div><h2 className="font-bold">Faturas dos cartões</h2><p className="mt-0.5 text-xs text-slate-500">Faturas abertas e saldos pendentes</p></div><Link to="/cartoes" className="text-xs font-semibold text-emerald-700 dark:text-amber-300">Ver cartões</Link></div>
        <ul className="divide-y divide-slate-100 dark:divide-zinc-800">{invoices.data.map(invoice => <li key={invoice.id} className="flex items-center justify-between gap-3 px-5 py-3 text-sm"><div><p className="font-medium">{invoice.cardName}</p><p className="text-xs text-slate-500">Vencimento: {formatDateBR(invoice.due_date)}</p></div><span className="font-mono-tabular font-semibold">{formatCurrencyFromCents(invoice.balance)}</span></li>)}</ul>
      </section>
    </div>
  </div></div>;
}
