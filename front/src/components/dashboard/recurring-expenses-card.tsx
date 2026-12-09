import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Check, LoaderCircle } from "lucide-react";
import {
  listPendingRecurring,
  payRecurring,
  type PendingOccurrence,
} from "#/domains/recurring/api.ts";
import { listCategories } from "#/domains/categories/queries.ts";
import {
  formatCurrencyFromCents,
  formatDateBR,
} from "#/lib/formatters/index.ts";

export function RecurringExpensesCard() {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<PendingOccurrence | null>(null);
  const [categoryId, setCategoryId] = useState("");
  const {
    data: items = [],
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
        ["recurring-expenses", "transactions", "dashboard", "categories"].map(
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
  const total = items.reduce((sum, item) => sum + item.amount, 0);
  return (
    <section className="rounded-2xl border border-slate-200 bg-white dark:border-zinc-800 dark:bg-[#12141a]">
      <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-zinc-800">
        <div>
          <h2 className="font-bold">Gastos recorrentes</h2>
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
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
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
            {isLoading ? (
              <tr>
                <td
                  colSpan={3}
                  className="px-5 py-5 text-center text-slate-500"
                >
                  Carregando...
                </td>
              </tr>
            ) : isError ? (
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
                        if (item.category_id) pay.mutate({ item });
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
