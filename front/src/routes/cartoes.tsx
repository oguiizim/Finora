import { createFileRoute } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CreditCard,
  Plus,
  ReceiptText,
  Pencil,
  X,
  ChevronRight,
  CircleDollarSign,
  Power,
  Trash2,
  CalendarDays,
} from "lucide-react";
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useAppUI } from "#/components/ui/theme-provider.tsx";
import { DateField } from "#/components/ui/date-field.tsx";
import { CategorySelect } from "#/components/ui/category-select.tsx";
import { CreditAmountField } from "#/components/ui/credit-amount-field.tsx";
import { listCategories } from "#/domains/categories/queries.ts";
import {
  businessToday,
  orderInvoices,
} from "#/domains/credit/invoice-order.ts";
import {
  activateCard,
  cancelPurchase,
  deactivateCard,
  deletePayment,
  deleteCard,
  getLimit,
  listCards,
  listCardPayments,
  listInstallments,
  listInvoices,
  listPayments,
  listPurchases,
  payInvoice,
  refundPurchase,
  reopenInvoice,
  revisePayment,
  saveCard,
  savePurchase,
  type Card,
  type Invoice,
  type Purchase,
  type CardPayment,
} from "#/domains/credit/api.ts";
import {
  centsToDecimalInput,
  formatCurrencyFromCents,
  formatDateBR,
  parseCurrencyInputToCents,
} from "#/lib/formatters/index.ts";

export const Route = createFileRoute("/cartoes")({ component: CardsPage });

// getRandomValues is available on HTTP origins where randomUUID may be absent.
const operationKey = () => {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
};
const today = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};
const field =
  "mt-1.5 min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-sm text-slate-900 focus:outline-none focus:ring-2 focus:ring-emerald-600 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-100 dark:focus:ring-amber-400";
const primary =
  "inline-flex min-h-10 items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 text-sm font-semibold text-white hover:bg-emerald-700 disabled:opacity-50 dark:bg-amber-400 dark:text-zinc-950 dark:hover:bg-amber-300";
const secondary =
  "inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border border-slate-200 px-4 text-sm font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800";
const panel =
  "rounded-2xl border border-slate-200 bg-white dark:border-zinc-800 dark:bg-[#12141a]";
const invoiceStatus = {
  OPEN: "Aberta",
  CLOSED: "Fechada",
  PAID: "Paga",
} as const;
const installmentStatus = {
  PENDING: "Pendente",
  PAID: "Paga",
  CANCELED: "Cancelada",
} as const;
type ModalState =
  | { kind: "card"; item?: Card }
  | { kind: "purchase"; item?: Purchase }
  | { kind: "payment"; invoice: Invoice; key: string }
  | { kind: "refund"; item: Purchase; key: string }
  | { kind: "cancel"; item: Purchase }
  | { kind: "deactivate"; item: Card }
  | { kind: "activate"; item: Card }
  | { kind: "delete-card"; item: Card }
  | { kind: "edit-payment"; item: CardPayment; key: string }
  | { kind: "delete-payment"; item: CardPayment; key: string }
  | null;

function Modal({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: ReactNode;
}) {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") close();
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [close]);
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-50 flex items-end justify-center bg-black/60 sm:items-center sm:p-4"
    >
      <div className="max-h-[92vh] w-full overflow-y-auto rounded-t-3xl border border-slate-200 bg-white p-5 shadow-2xl dark:border-zinc-800 dark:bg-[#12141a] sm:max-w-lg sm:rounded-2xl sm:p-6">
        <div className="mb-5 flex items-start justify-between gap-4">
          <h2 className="text-lg font-bold">{title}</h2>
          <button
            type="button"
            onClick={close}
            aria-label="Fechar"
            className="rounded-lg p-2 text-slate-500 hover:bg-slate-100 dark:hover:bg-zinc-800"
          >
            <X className="size-4" />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}
function QueryState({
  loading,
  error,
  children,
}: {
  loading: boolean;
  error: boolean;
  children: ReactNode;
}) {
  if (loading)
    return <p className="p-5 text-sm text-slate-500">Carregando...</p>;
  if (error)
    return (
      <p role="alert" className="p-5 text-sm text-red-600">
        Não foi possível carregar os dados. Atualize a página para tentar
        novamente.
      </p>
    );
  return <>{children}</>;
}
function CardsPage() {
  const client = useQueryClient();
  const { showToast } = useAppUI();
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [invoiceId, setInvoiceId] = useState<number | null>(null);
  const [tab, setTab] = useState<"invoices" | "purchases" | "history">(
    "invoices",
  );
  const [modal, setModal] = useState<ModalState>(null);
  const cards = useQuery({ queryKey: ["cards"], queryFn: listCards });
  const selected =
    cards.data?.find((c) => c.id === selectedId) ??
    cards.data?.find((c) => c.is_active) ??
    cards.data?.[0];
  const cardId = selected?.id;
  const limit = useQuery({
    queryKey: ["credit", cardId, "limit"],
    refetchInterval: 60_000,
    queryFn: () => getLimit(cardId!),
    enabled: !!cardId,
  });
  const invoices = useQuery({
    queryKey: ["credit", cardId, "invoices"],
    refetchInterval: 60_000,
    queryFn: () => listInvoices(cardId!),
    enabled: !!cardId,
  });
  const purchases = useQuery({
    queryKey: ["credit", cardId, "purchases"],
    refetchInterval: 60_000,
    queryFn: () => listPurchases(cardId!),
    enabled: !!cardId,
  });
  const categories = useQuery({
    queryKey: ["categories"],
    queryFn: () => listCategories(),
  });
  const orderedInvoices = selected
    ? orderInvoices(invoices.data ?? [], selected)
    : [];
  const invoice =
    orderedInvoices.find((i) => i.id === invoiceId) ?? orderedInvoices[0];
  const installments = useQuery({
    queryKey: ["credit", cardId, "installments", invoice?.id],
    refetchInterval: 60_000,
    queryFn: () => listInstallments(invoice!.id),
    enabled: !!invoice,
  });
  const payments = useQuery({
    queryKey: ["credit", cardId, "payments", invoice?.id],
    queryFn: () => listPayments(invoice!.id),
    enabled: !!invoice,
  });
  const history = useQuery({
    queryKey: ["credit", cardId, "history"],
    queryFn: () => listCardPayments(cardId!),
    enabled: !!cardId && tab === "history",
  });
  const refresh = async () => {
    await Promise.all(
      [
        "cards",
        "credit",
        "transactions",
        "dashboard",
        "categories",
        "recurring-expenses",
      ].map((key) => client.invalidateQueries({ queryKey: [key] })),
    );
  };
  const action = useMutation({
    mutationFn: async (fn: () => Promise<unknown>) => fn(),
    onSuccess: async () => {
      setModal(null);
      await refresh();
      showToast("Alterações salvas.", "success");
    },
    onError: (e: Error) => showToast(e.message, "error"),
  });
  const perform = (fn: () => Promise<unknown>) => action.mutate(fn);
  return (
    <div className="space-y-6 pb-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">
            Cartões de crédito
          </h1>
          <p className="mt-1 text-xs text-slate-500">
            Compras, limites e faturas em um só lugar.
          </p>
        </div>
        <button className={primary} onClick={() => setModal({ kind: "card" })}>
          <Plus className="size-4" /> Novo cartão
        </button>
      </header>
      <QueryState loading={cards.isLoading} error={cards.isError}>
        {!cards.data?.length ? (
          <div className={`${panel} p-8 text-center`}>
            <CreditCard className="mx-auto size-9 text-emerald-600 dark:text-amber-400" />
            <h2 className="mt-3 font-bold">Seu primeiro cartão</h2>
            <p className="mt-1 text-sm text-slate-500">
              Cadastre um cartão para acompanhar suas compras e faturas.
            </p>
            <button
              className={`${primary} mt-5`}
              onClick={() => setModal({ kind: "card" })}
            >
              Cadastrar cartão
            </button>
          </div>
        ) : (
          <>
            <div
              className="flex gap-2 overflow-x-auto pb-1"
              aria-label="Selecionar cartão"
            >
              {cards.data.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  onClick={() => {
                    setSelectedId(c.id);
                    setInvoiceId(null);
                  }}
                  className={`flex min-w-40 items-center gap-2 rounded-xl border px-4 py-3 text-left text-sm font-semibold ${c.id === cardId ? "border-emerald-600 bg-emerald-50 text-emerald-800 dark:border-amber-400 dark:bg-amber-400/10 dark:text-amber-300" : "border-slate-200 bg-white text-slate-600 dark:border-zinc-800 dark:bg-[#12141a] dark:text-zinc-300"}`}
                >
                  <CreditCard className="size-4 shrink-0" />
                  <span className="truncate">
                    {c.name}
                    {!c.is_active && " · inativo"}
                  </span>
                </button>
              ))}
            </div>
            {selected && (
              <>
                <section className={`${panel} overflow-hidden`}>
                  <div className="grid lg:grid-cols-[minmax(0,1.3fr)_1fr]">
                    <div className="bg-white px-6 py-6 text-slate-900 dark:bg-zinc-900 dark:text-white">
                      <div className="flex items-start justify-between gap-3">
                        <div>
                          <p className="text-sm text-slate-500 dark:text-amber-300">
                            Limite disponível
                          </p>
                          {limit.isLoading ? (
                            <p className="mt-2 text-2xl">Carregando...</p>
                          ) : limit.isError ? (
                            <p className="mt-2 text-sm text-red-600 dark:text-red-200">
                              Não foi possível carregar o limite.
                            </p>
                          ) : (
                            <p className="mt-2 text-3xl font-bold tracking-tight font-mono-tabular sm:text-4xl">
                              {formatCurrencyFromCents(
                                limit.data?.available ?? 0,
                              )}
                            </p>
                          )}
                        </div>
                        <CreditCard className="size-7 text-emerald-600 dark:text-amber-400" />
                      </div>
                      <div className="mt-7 h-1.5 overflow-hidden rounded-full bg-slate-200 dark:bg-white/15">
                        <div
                          className="h-full rounded-full bg-emerald-600 dark:bg-amber-400"
                          style={{
                            width: `${limit.data?.total ? Math.min(100, Math.max(0, (limit.data.committed / limit.data.total) * 100)) : 0}%`,
                          }}
                        />
                      </div>
                      <div className="mt-3 flex flex-wrap justify-between gap-2 text-xs text-slate-600 dark:text-zinc-300">
                        <span>
                          Comprometido{" "}
                          <span className="font-mono-tabular">
                            {limit.data
                              ? formatCurrencyFromCents(limit.data.committed)
                              : "—"}
                          </span>
                        </span>
                        <span>
                          Limite total{" "}
                          <span className="font-mono-tabular">
                            {limit.data
                              ? formatCurrencyFromCents(limit.data.total)
                              : "—"}
                          </span>
                        </span>
                      </div>
                    </div>
                    <div className="flex flex-col justify-between gap-5 bg-slate-100 p-6 dark:bg-zinc-800">
                      <div>
                        <div className="flex items-center gap-2">
                          <h2 className="text-xl font-bold">{selected.name}</h2>
                          {!selected.is_active && (
                            <span className="rounded-full bg-slate-100 px-2 py-1 text-xs text-slate-600 dark:bg-zinc-800 dark:text-zinc-400">
                              Inativo
                            </span>
                          )}
                        </div>
                        <p className="mt-2 text-sm text-slate-500 dark:text-zinc-400">
                          Fecha dia {selected.closing_day} · vence dia{" "}
                          {selected.due_day}
                        </p>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        {selected.is_active ? (
                          <>
                            <button
                              className={primary}
                              onClick={() => setModal({ kind: "purchase" })}
                            >
                              <Plus className="size-4" /> Nova compra
                            </button>
                            <button
                              className={secondary}
                              onClick={() =>
                                setModal({ kind: "card", item: selected })
                              }
                            >
                              <Pencil className="size-4" /> Editar
                            </button>
                            <button
                              className={secondary}
                              onClick={() =>
                                setModal({ kind: "deactivate", item: selected })
                              }
                            >
                              <Power className="size-4" /> Desativar
                            </button>
                          </>
                        ) : (
                          <button
                            className={primary}
                            onClick={() =>
                              setModal({ kind: "activate", item: selected })
                            }
                          >
                            Reativar cartão
                          </button>
                        )}
                        <button
                          className={`${secondary} text-red-600 dark:text-red-400`}
                          onClick={() =>
                            setModal({ kind: "delete-card", item: selected })
                          }
                        >
                          <Trash2 className="size-4" /> Excluir cartão
                        </button>
                      </div>
                    </div>
                  </div>
                </section>
                <div
                  className="flex gap-6 border-b border-slate-200 dark:border-zinc-800"
                  role="tablist"
                  aria-label="Detalhes do cartão"
                >
                  {(
                    [
                      ["invoices", "Faturas"],
                      ["purchases", "Compras"],
                      ["history", "Histórico"],
                    ] as const
                  ).map(([key, label]) => (
                    <button
                      key={key}
                      role="tab"
                      aria-selected={tab === key}
                      onClick={() => setTab(key)}
                      className={`border-b-2 px-1 pb-3 text-sm font-semibold ${tab === key ? "border-emerald-600 text-emerald-700 dark:border-amber-400 dark:text-amber-300" : "border-transparent text-slate-500"}`}
                    >
                      {label}
                    </button>
                  ))}
                </div>
                {tab === "invoices" ? (
                  <div className="grid items-start gap-4 lg:grid-cols-[minmax(220px,0.8fr)_minmax(0,1.5fr)]">
                    <section className={`${panel} overflow-hidden`}>
                      <div className="border-b border-slate-100 p-4 dark:border-zinc-800">
                        <h2 className="font-bold">Faturas</h2>
                        <p className="mt-1 text-xs text-slate-500">
                          Abertas, futuras e histórico
                        </p>
                      </div>
                      <QueryState
                        loading={invoices.isLoading}
                        error={invoices.isError}
                      >
                        {!invoices.data?.length ? (
                          <p className="p-5 text-sm text-slate-500">
                            As faturas aparecem quando você registra uma compra.
                          </p>
                        ) : (
                          <div>
                            {orderedInvoices.map((i) => (
                              <button
                                key={i.id}
                                onClick={() => setInvoiceId(i.id)}
                                className={`flex w-full items-center justify-between gap-3 border-b border-slate-100 p-4 text-left last:border-0 dark:border-zinc-800 ${i.id === invoice?.id ? "bg-emerald-50 dark:bg-amber-400/10" : "hover:bg-slate-50 dark:hover:bg-zinc-900"}`}
                              >
                                <span>
                                  <span className="block text-sm font-semibold">
                                    Vence em {formatDateBR(i.due_date)}
                                  </span>
                                  <span className="mt-1 block text-xs text-slate-500">
                                    {invoiceStatus[i.status]} · fecha{" "}
                                    {formatDateBR(i.closing_date)}
                                  </span>
                                </span>
                                <span className="flex items-center gap-2 text-sm font-bold font-mono-tabular">
                                  {formatCurrencyFromCents(i.balance)}
                                  <ChevronRight className="size-4 text-slate-400" />
                                </span>
                              </button>
                            ))}
                          </div>
                        )}
                      </QueryState>
                    </section>
                    <section className={panel}>
                      {invoice ? (
                        <>
                          <div className="flex flex-wrap items-start justify-between gap-4 border-b border-slate-100 p-5 dark:border-zinc-800">
                            <div>
                              <p className="inline-flex items-center gap-2 rounded-lg bg-emerald-50 px-3 py-2 text-sm font-bold text-emerald-800 dark:bg-amber-400/10 dark:text-amber-300">
                                <CalendarDays className="size-4" /> Vence em{" "}
                                {formatDateBR(invoice.due_date)}
                              </p>
                              <h2 className="mt-1 text-2xl font-bold font-mono-tabular">
                                {formatCurrencyFromCents(invoice.balance)}
                              </h2>
                              <p className="mt-1 text-xs text-slate-500">
                                {invoiceStatus[invoice.status]} · Total{" "}
                                <span className="font-mono-tabular">
                                  {formatCurrencyFromCents(invoice.total)}
                                </span>{" "}
                                · Pago{" "}
                                <span className="font-mono-tabular">
                                  {formatCurrencyFromCents(invoice.paid)}
                                </span>
                              </p>
                            </div>
                            <div className="flex flex-wrap items-center gap-2">
                              {invoice.status === "OPEN" ? (
                                <span className="inline-flex min-h-10 items-center rounded-xl border border-emerald-200 px-3 text-sm font-semibold text-emerald-700 dark:border-amber-400/30 dark:text-amber-300">
                                  Fatura aberta
                                </span>
                              ) : (
                                selected.is_active &&
                                invoice.closing_date >= businessToday() && (
                                  <button
                                    type="button"
                                    className={secondary}
                                    disabled={action.isPending}
                                    onClick={() =>
                                      perform(() => reopenInvoice(invoice.id))
                                    }
                                  >
                                    Abrir fatura
                                  </button>
                                )
                              )}
                              {invoice.balance > 0 && (
                                <button
                                  className={primary}
                                  onClick={() =>
                                    setModal({
                                      kind: "payment",
                                      invoice,
                                      key: operationKey(),
                                    })
                                  }
                                >
                                  <CircleDollarSign className="size-4" /> Pagar
                                  fatura
                                </button>
                              )}
                            </div>
                          </div>
                          <div className="p-5">
                            <h3 className="font-semibold">Parcelas</h3>
                            <QueryState
                              loading={installments.isLoading}
                              error={installments.isError}
                            >
                              {!installments.data?.length ? (
                                <p className="mt-3 text-sm text-slate-500">
                                  Nenhuma parcela nesta fatura.
                                </p>
                              ) : (
                                <ul className="mt-3 divide-y divide-slate-100 dark:divide-zinc-800">
                                  {installments.data.map((x) => (
                                    <li
                                      key={x.id}
                                      className="flex items-center justify-between gap-3 py-3 text-sm"
                                    >
                                      <span>
                                        <span className="font-medium">
                                          {purchases.data?.find(
                                            (p) => p.id === x.purchase_id,
                                          )?.description ??
                                            `Compra #${x.purchase_id}`}
                                        </span>
                                        <span className="mt-1 block text-xs text-slate-500">
                                          {purchases.data?.find(
                                            (p) => p.id === x.purchase_id,
                                          )?.installments === 1
                                            ? "Avulsa"
                                            : `Parcela ${x.installment_number}`}{" "}
                                          · {installmentStatus[x.status]}
                                        </span>
                                      </span>
                                      <span className="font-semibold font-mono-tabular">
                                        {formatCurrencyFromCents(x.amount)}
                                      </span>
                                    </li>
                                  ))}
                                </ul>
                              )}
                            </QueryState>
                            {(payments.isLoading ||
                              payments.isError ||
                              !!payments.data?.length) && (
                              <>
                                <h3 className="mt-6 font-semibold">
                                  Pagamentos
                                </h3>
                                <QueryState
                                  loading={payments.isLoading}
                                  error={payments.isError}
                                >
                                  {payments.data?.length ? (
                                    <ul className="mt-3 divide-y divide-slate-100 dark:divide-zinc-800">
                                      {payments.data.map((p) => (
                                        <li
                                          key={p.id}
                                          className="flex justify-between py-3 text-sm"
                                        >
                                          <span>
                                            {formatDateBR(p.payment_date)}
                                          </span>
                                          <span className="font-semibold font-mono-tabular">
                                            {formatCurrencyFromCents(p.amount)}
                                          </span>
                                        </li>
                                      ))}
                                    </ul>
                                  ) : (
                                    <p className="mt-2 text-sm text-slate-500">
                                      Nenhum pagamento registrado.
                                    </p>
                                  )}
                                </QueryState>
                              </>
                            )}
                          </div>
                        </>
                      ) : (
                        <div className="p-8 text-center text-sm text-slate-500">
                          <ReceiptText className="mx-auto mb-3 size-8 text-slate-400" />
                          Selecione uma fatura para ver os detalhes.
                        </div>
                      )}
                    </section>
                  </div>
                ) : tab === "purchases" ? (
                  <section className={panel}>
                    <div className="border-b border-slate-100 p-5 dark:border-zinc-800">
                      <h2 className="font-bold">Compras registradas</h2>
                      <p className="mt-1 text-xs text-slate-500">
                        O valor total compromete o limite desde a compra.
                      </p>
                    </div>
                    <QueryState
                      loading={purchases.isLoading}
                      error={purchases.isError}
                    >
                      {!purchases.data?.length ? (
                        <p className="p-5 text-sm text-slate-500">
                          Nenhuma compra registrada neste cartão.
                        </p>
                      ) : (
                        <ul className="divide-y divide-slate-100 dark:divide-zinc-800">
                          {purchases.data.map((p) => (
                            <li
                              key={p.id}
                              className="flex flex-wrap items-center justify-between gap-3 p-4 sm:px-5"
                            >
                              <div className="min-w-0">
                                <p className="font-semibold">{p.description}</p>
                                <p className="mt-1 text-xs text-slate-500">
                                  {formatDateBR(p.purchase_date)} ·{" "}
                                  {p.installments}{" "}
                                  {p.installments === 1
                                    ? "parcela"
                                    : "parcelas"}
                                  {p.status === "CANCELED" && " · Cancelada"}
                                </p>
                              </div>
                              <div className="flex flex-wrap items-center gap-2">
                                <span className="mr-2 text-sm font-bold font-mono-tabular">
                                  {formatCurrencyFromCents(p.total_amount)}
                                </span>
                                {p.status === "ACTIVE" && (
                                  <>
                                    {selected.is_active && (
                                      <>
                                        <button
                                          className={secondary}
                                          onClick={() =>
                                            setModal({
                                              kind: "purchase",
                                              item: p,
                                            })
                                          }
                                        >
                                          Editar
                                        </button>
                                        <button
                                          className={secondary}
                                          onClick={() =>
                                            setModal({
                                              kind: "cancel",
                                              item: p,
                                            })
                                          }
                                        >
                                          Cancelar
                                        </button>
                                      </>
                                    )}
                                    <button
                                      className={secondary}
                                      onClick={() =>
                                        setModal({
                                          kind: "refund",
                                          item: p,
                                          key: operationKey(),
                                        })
                                      }
                                    >
                                      Estornar
                                    </button>
                                  </>
                                )}
                              </div>
                            </li>
                          ))}
                        </ul>
                      )}
                    </QueryState>
                  </section>
                ) : (
                  <section className={panel}>
                    <div className="border-b border-slate-100 p-5 dark:border-zinc-800">
                      <h2 className="font-bold">Histórico de pagamentos</h2>
                      <p className="mt-1 text-xs text-slate-500">
                        Alterações ajustam o saldo da fatura e o histórico
                        financeiro.
                      </p>
                    </div>
                    {history.isError ? (
                      <div
                        role="alert"
                        className="space-y-2 p-5 text-sm text-red-600 dark:text-red-400"
                      >
                        <p>
                          Não foi possível carregar o histórico:{" "}
                          {history.error instanceof Error
                            ? history.error.message
                            : "erro na API"}
                        </p>
                        <button
                          type="button"
                          className={secondary}
                          onClick={() => void history.refetch()}
                        >
                          Tentar novamente
                        </button>
                      </div>
                    ) : (
                      <QueryState loading={history.isLoading} error={false}>
                        {!history.data?.length ? (
                          <p className="p-5 text-sm text-slate-500">
                            Nenhum pagamento registrado neste cartão.
                          </p>
                        ) : (
                          <ul className="divide-y divide-slate-100 dark:divide-zinc-800">
                            {history.data.map((p) => (
                              <li
                                key={p.id}
                                className="flex flex-wrap items-center justify-between gap-3 p-5"
                              >
                                <div>
                                  <p className="font-semibold">
                                    Pagamento em {formatDateBR(p.payment_date)}
                                  </p>
                                  <p className="mt-1 text-xs text-slate-500">
                                    Fatura com vencimento em{" "}
                                    {formatDateBR(p.invoice_due_date)}
                                  </p>
                                </div>
                                <div className="flex flex-wrap items-center gap-2">
                                  <span className="mr-2 font-semibold font-mono-tabular">
                                    {formatCurrencyFromCents(p.amount)}
                                  </span>
                                  <button
                                    type="button"
                                    className={secondary}
                                    onClick={() =>
                                      setModal({
                                        kind: "edit-payment",
                                        item: p,
                                        key: operationKey(),
                                      })
                                    }
                                  >
                                    Editar
                                  </button>
                                  <button
                                    type="button"
                                    className={secondary}
                                    onClick={() =>
                                      setModal({
                                        kind: "delete-payment",
                                        item: p,
                                        key: operationKey(),
                                      })
                                    }
                                  >
                                    Excluir
                                  </button>
                                </div>
                              </li>
                            ))}
                          </ul>
                        )}
                      </QueryState>
                    )}
                  </section>
                )}
              </>
            )}
          </>
        )}
      </QueryState>
      {modal && (
        <CreditForm
          key={`${modal.kind}-${"item" in modal ? modal.item?.id : "invoice" in modal ? modal.invoice.id : "new"}`}
          modal={modal}
          categories={categories.data ?? []}
          categoriesUnavailable={categories.isError || categories.isLoading}
          pending={action.isPending}
          close={() => {
            if (!action.isPending) setModal(null);
          }}
          perform={perform}
          card={selected}
        />
      )}
    </div>
  );
}

function CreditForm({
  modal,
  categories,
  categoriesUnavailable,
  pending,
  close,
  perform,
  card,
}: {
  modal: Exclude<ModalState, null>;
  categories: { id: string; name: string; icon: string; color: string }[];
  categoriesUnavailable: boolean;
  pending: boolean;
  close: () => void;
  perform: (fn: () => Promise<unknown>) => void;
  card?: Card;
}) {
  const cardItem = modal.kind === "card" ? modal.item : undefined;
  const purchase = modal.kind === "purchase" ? modal.item : undefined;
  const [name, setName] = useState(
    cardItem?.name ?? purchase?.description ?? "",
  );
  const [amount, setAmount] = useState(
    cardItem
      ? centsToDecimalInput(cardItem.credit_limit)
      : purchase
        ? centsToDecimalInput(purchase.total_amount)
        : modal.kind === "payment"
          ? centsToDecimalInput(modal.invoice.balance)
          : modal.kind === "edit-payment"
            ? centsToDecimalInput(modal.item.amount)
            : "",
  );
  const [closing, setClosing] = useState(String(cardItem?.closing_day ?? 10));
  const [due, setDue] = useState(String(cardItem?.due_day ?? 17));
  const [count, setCount] = useState(String(purchase?.installments ?? 1));
  const [date, setDate] = useState(purchase?.purchase_date ?? today());
  const [category, setCategory] = useState(
    purchase?.category_id ? String(purchase.category_id) : "",
  );
  const [error, setError] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError("");
    if (
      (modal.kind === "card" ||
        modal.kind === "purchase" ||
        modal.kind === "payment" ||
        modal.kind === "edit-payment") &&
      !/^(?:\d+|\d{1,3}(?:\.\d{3})+)(?:,\d{1,2})?$|^\d+\.\d{1,2}$/.test(
        amount.trim(),
      )
    ) {
      setError("Informe um valor válido, como 150,00.");
      return;
    }
    const cents = parseCurrencyInputToCents(amount);
    if (!Number.isSafeInteger(cents)) {
      setError("O valor informado é muito alto.");
      return;
    }
    if (modal.kind === "card") {
      if (!name.trim() || cents < 1) {
        setError("Informe um nome e um limite maior que zero.");
        return;
      }
      perform(() =>
        saveCard(
          {
            name: name.trim(),
            credit_limit: cents,
            closing_day: Number(closing),
            due_day: Number(due),
          },
          cardItem?.id,
        ),
      );
    }
    if (modal.kind === "purchase" && card) {
      if (
        !name.trim() ||
        !category ||
        cents < 1 ||
        !date ||
        Number(count) < 1 ||
        Number(count) > 10000 ||
        Number(count) > cents
      ) {
        setError(
          "Confira a descrição, o valor, a data e a quantidade de parcelas.",
        );
        return;
      }
      perform(() =>
        savePurchase(
          card.id,
          {
            description: name.trim(),
            total_amount: cents,
            installments: Number(count),
            purchase_date: date,
            category_id: category ? Number(category) : null,
          },
          purchase?.id,
        ),
      );
    }
    if (modal.kind === "payment") {
      if (cents < 1 || cents > modal.invoice.balance || !date) {
        setError(
          "Informe uma data e um valor entre R$ 0,01 e o saldo da fatura.",
        );
        return;
      }
      perform(() => payInvoice(modal.invoice.id, cents, date, modal.key));
    }
    if (modal.kind === "edit-payment") {
      if (cents < 1) {
        setError("Informe um valor maior que zero.");
        return;
      }
      perform(() => revisePayment(modal.item.id, cents, modal.key));
    }
    if (modal.kind === "delete-payment")
      perform(() => deletePayment(modal.item.id, modal.key));
    if (modal.kind === "delete-card") perform(() => deleteCard(modal.item.id));
    if (modal.kind === "refund") {
      if (!date) {
        setError("Informe a data em que recebeu o estorno.");
        return;
      }
      perform(() => refundPurchase(modal.item.id, date, modal.key));
    }
    if (modal.kind === "cancel") perform(() => cancelPurchase(modal.item.id));
    if (modal.kind === "deactivate")
      perform(() => deactivateCard(modal.item.id));
    if (modal.kind === "activate") perform(() => activateCard(modal.item.id));
  };
  const title =
    modal.kind === "delete-card"
      ? "Excluir cartão definitivamente?"
      : modal.kind === "card"
        ? cardItem
          ? "Editar cartão"
          : "Novo cartão"
        : modal.kind === "purchase"
          ? purchase
            ? "Editar compra"
            : "Nova compra"
          : modal.kind === "edit-payment"
            ? "Editar pagamento"
            : modal.kind === "delete-payment"
              ? "Excluir pagamento?"
              : modal.kind === "payment"
                ? "Pagar fatura"
                : modal.kind === "refund"
                  ? "Registrar estorno recebido"
                  : modal.kind === "cancel"
                    ? "Cancelar compra?"
                    : modal.kind === "activate"
                      ? "Reativar cartão?"
                      : "Desativar cartão?";
  return (
    <Modal title={title} close={close}>
      <form onSubmit={submit} className="space-y-4">
        {(modal.kind === "card" || modal.kind === "purchase") && (
          <label className="block text-xs font-semibold">
            {modal.kind === "card" ? "Nome do cartão" : "Descrição"}
            <input
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              className={field}
              placeholder={
                modal.kind === "card"
                  ? "Ex.: Cartão principal"
                  : "Ex.: Compra no mercado"
              }
            />
          </label>
        )}
        {(modal.kind === "card" ||
          modal.kind === "purchase" ||
          modal.kind === "payment" ||
          modal.kind === "edit-payment") && (
          <CreditAmountField
            label={
              modal.kind === "card"
                ? "Limite total"
                : modal.kind === "payment" || modal.kind === "edit-payment"
                  ? "Valor do pagamento"
                  : "Valor total"
            }
            value={amount}
            onChange={setAmount}
          />
        )}
        {modal.kind === "card" && (
          <div className="grid grid-cols-2 gap-3">
            <label className="text-xs font-semibold">
              Dia de fechamento
              <input
                type="number"
                min="1"
                max="31"
                required
                value={closing}
                onChange={(e) => setClosing(e.target.value)}
                className={field}
              />
            </label>
            <label className="text-xs font-semibold">
              Dia de vencimento
              <input
                type="number"
                min="1"
                max="31"
                required
                value={due}
                onChange={(e) => setDue(e.target.value)}
                className={field}
              />
            </label>
          </div>
        )}
        {modal.kind === "purchase" && (
          <>
            <div className="grid grid-cols-2 gap-3">
              <DateField
                label="Data da compra"
                value={date}
                onChange={setDate}
              />
              <label className="text-xs font-semibold">
                Parcelas
                <input
                  type="number"
                  min="1"
                  max="10000"
                  required
                  value={count}
                  onChange={(e) => setCount(e.target.value)}
                  className={field}
                />
              </label>
            </div>
            <div className="block text-xs font-semibold">
              Categoria
              <CategorySelect
                value={category}
                onChange={setCategory}
                categories={categories}
              />
            </div>
          </>
        )}
        {modal.kind === "purchase" && categoriesUnavailable && (
          <p role="status" className="text-sm text-slate-500">
            Carregue as categorias antes de salvar. Se o problema persistir,
            atualize a página.
          </p>
        )}
        {(modal.kind === "payment" || modal.kind === "refund") && (
          <DateField
            label={
              modal.kind === "payment"
                ? "Data do pagamento"
                : "Data do recebimento"
            }
            value={date}
            onChange={setDate}
          />
        )}
        {modal.kind === "refund" && (
          <p className="text-sm leading-6 text-slate-600 dark:text-zinc-300">
            Registre este estorno somente se você já recebeu a devolução em
            dinheiro. O valor pago referente a {modal.item.description} será
            lançado como entrada e as parcelas restantes serão canceladas.
          </p>
        )}
        {modal.kind === "cancel" && (
          <p className="text-sm leading-6 text-slate-600 dark:text-zinc-300">
            As parcelas de {modal.item.description} serão canceladas. Se houver
            valor já pago referente a esta compra, use a opção de estorno após
            receber a devolução.
          </p>
        )}
        {modal.kind === "activate" && (
          <p className="text-sm leading-6 text-slate-600 dark:text-zinc-300">
            O cartão {modal.item.name} voltará a aceitar compras e recorrências.
          </p>
        )}
        {modal.kind === "deactivate" && (
          <p className="text-sm leading-6 text-slate-600 dark:text-zinc-300">
            {modal.item.name} ficará inativo e o histórico será mantido. Cartões
            com parcelas pendentes ou recorrências ativas não podem ser
            desativados.
          </p>
        )}
        {modal.kind === "delete-card" && (
          <p className="text-sm leading-6 text-slate-600 dark:text-zinc-300">
            O cartão <strong>{modal.item.name}</strong>, suas compras, faturas,
            pagamentos, estornos e recorrências vinculadas serão excluídos
            permanentemente. Os lançamentos relacionados também serão removidos
            do seu histórico financeiro.{" "}
            <strong>Esta ação não pode ser desfeita.</strong>
          </p>
        )}
        {modal.kind === "delete-payment" && (
          <p className="text-sm leading-6 text-slate-600 dark:text-zinc-300">
            O pagamento de{" "}
            <span className="font-mono-tabular">
              {formatCurrencyFromCents(modal.item.amount)}
            </span>{" "}
            será removido do saldo da fatura. A correção será registrada no
            histórico financeiro.
          </p>
        )}
        {error && (
          <p role="alert" className="text-sm text-red-600">
            {error}
          </p>
        )}
        <div className="flex flex-col-reverse gap-2 pt-2 sm:flex-row">
          <button
            type="button"
            onClick={close}
            disabled={pending}
            className={secondary}
          >
            Voltar
          </button>
          <button
            disabled={
              pending || (modal.kind === "purchase" && categoriesUnavailable)
            }
            className={`${primary} flex-1`}
          >
            {pending
              ? "Salvando..."
              : modal.kind === "delete-card"
                ? "Excluir definitivamente"
                : modal.kind === "delete-payment"
                  ? "Excluir pagamento"
                  : modal.kind === "payment"
                    ? "Registrar pagamento"
                    : modal.kind === "refund"
                      ? "Confirmar estorno"
                      : modal.kind === "cancel"
                        ? "Cancelar compra"
                        : modal.kind === "deactivate"
                          ? "Desativar cartão"
                          : modal.kind === "activate"
                            ? "Reativar cartão"
                            : "Salvar"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
