import { clearSession, saveSession, sessionGeneration, type AuthSession } from "#/lib/auth.ts";
import { resolvePeriodRange } from "./calculations.ts";
import { financialImpact } from "./financial-impact.ts";
import { apiBase } from "./api-base.ts";

export interface TransactionWithCategory {
  id: string;
  type: "INCOME" | "EXPENSE";
  status: "PENDING" | "PAID" | "CANCELLED";
  financialRole: "NORMAL" | "CREDIT_PURCHASE" | "INVOICE_PAYMENT";
  description: string;
  amountInCents: number;
  date: string;
  categoryId: string | null;
  categoryName: string | null;
  categoryColor: string | null;
  categoryIcon: string | null;
  createdAt: Date;
  updatedAt: Date;
}
export interface ListTransactionsResult {
  items: TransactionWithCategory[];
  totalCount: number;
  page: number;
  pageSize: number;
  totalPages: number;
  summary: {
    incomeInCents: number;
    expenseInCents: number;
    balanceInCents: number;
    balanceStatus: "POSITIVE" | "NEGATIVE" | "ZERO";
  };
  periodRange: ReturnType<typeof resolvePeriodRange>;
}
export const API = apiBase(import.meta.env.PROD, import.meta.env.VITE_API_URL);

async function request(path: string, init: RequestInit = {}) {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  return fetch(`${API}${path}`, { ...init, headers, credentials: "include" });
}
let refreshInFlight: Promise<boolean> | null = null;
async function performRefresh(generation: number): Promise<boolean> {
  const response = await request("/auth/refresh", { method: "POST" });
  if (response.status === 401) {
    // A different tab may have rotated the shared refresh cookie first.
    for (let attempt = 0; attempt < 3; attempt++) {
      await new Promise(resolve => setTimeout(resolve, 100));
      if (generation !== sessionGeneration()) return false;
      const current = await request("/auth/me");
      if (current.ok) {
        const next = await current.json() as AuthSession;
        if (generation !== sessionGeneration()) return false;
        saveSession(next);
        return true;
      }
      if (current.status !== 401) throw new Error("Não foi possível verificar a sessão. Tente novamente.");
    }
    if (generation === sessionGeneration()) clearSession();
    return false;
  }
  if (!response.ok) throw new Error("Não foi possível renovar a sessão. Tente novamente.");
  const next = (await response.json()) as AuthSession;
  if (generation !== sessionGeneration()) return false;
  saveSession(next);
  return true;
}
function refreshSession(): Promise<boolean> {
  if (!refreshInFlight) {
    const generation = sessionGeneration();
    const run = async () => {
      if (generation !== sessionGeneration()) return false;
      // Another tab may already have rotated the shared cookies while we waited.
      const current = await request("/auth/me");
      if (current.ok) {
        const next = await current.json() as AuthSession;
        if (generation !== sessionGeneration()) return false;
        saveSession(next); return true;
      }
      if (current.status !== 401) throw new Error("Não foi possível verificar a sessão. Tente novamente.");
      return performRefresh(generation);
    };
    const locks = typeof navigator !== "undefined" ? navigator.locks : undefined;
    refreshInFlight = (locks ? locks.request("finora-refresh", run) : run()).finally(() => { refreshInFlight = null; });
  }
  return refreshInFlight;
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  let response = await request(path, init);
  if (response.status === 401 && !["/auth/login", "/auth/register", "/auth/refresh"].includes(path)) {
    if (await refreshSession()) response = await request(path, init);
  }
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    const error = new Error(body.error ?? "Não foi possível comunicar com a API.") as Error & { status: number };
    error.status = response.status;
    throw error;
  }
  return response.status === 204 ? (undefined as T) : response.json();
}

const colors = [
  "#ef4444",
  "#f97316",
  "#eab308",
  "#22c55e",
  "#06b6d4",
  "#3b82f6",
  "#8b5cf6",
  "#ec4899",
];
export function mapTransaction(t: any): TransactionWithCategory {
  return {
    id: String(t.id),
    type: t.type,
    status: t.status,
    financialRole: t.financial_role ?? "NORMAL",
    description: t.name,
    amountInCents: t.amount,
    date: String(t.date).slice(0, 10),
    categoryId: t.category_id ? String(t.category_id) : null,
    categoryName: t.category_name ?? null,
    categoryColor:
      colors[(Number(t.category_id) || 0) % colors.length] ?? "#22c55e",
    categoryIcon: "tag",
    createdAt: new Date(t.created_at),
    updatedAt: new Date(t.updated_at),
  };
}
export async function getAllTransactions() {
  const data = await apiFetch<{ transactions: any[] }>("/transaction/all");
  return data.transactions.map(mapTransaction);
}
export async function listTransactions({
  data = {} as any,
}: {
  data?: any;
}): Promise<ListTransactionsResult> {
  const range = resolvePeriodRange(
    data.period ?? "THIS_MONTH",
    data.startDate,
    data.endDate,
  );
  let items = await getAllTransactions();
  items = items
    .filter(
      (transaction) =>
        transaction.date >= range.startDate &&
        transaction.date <= range.endDate,
    )
    .filter(
      (transaction) =>
        !data.type || data.type === "ALL" || transaction.type === data.type,
    )
    .filter(
      (transaction) =>
        !data.categoryId ||
        data.categoryId === "ALL" ||
        transaction.categoryId === String(data.categoryId),
    )
    .filter((transaction) => {
      if (!data.search) return true;
      const search = String(data.search).trim().toLocaleLowerCase("pt-BR");
      return transaction.description
        .toLocaleLowerCase("pt-BR")
        .includes(search);
    });
  items.sort((a, b) => {
    const value =
      data.sortBy === "amount"
        ? a.amountInCents - b.amountInCents
        : a.date.localeCompare(b.date);
    return data.sortOrder === "asc" ? value : -value;
  });
  const {income:incomeInCents,expense:expenseInCents,cash:balanceInCents} = items.reduce((sum,item)=>{ const v=financialImpact(item); return {income:sum.income+v.income,expense:sum.expense+v.expense,cash:sum.cash+v.cash}; },{income:0,expense:0,cash:0});
  const page = data.page ?? 1;
  const pageSize = data.all ? Math.max(items.length, 1) : (data.pageSize ?? 50);
  const start = (page - 1) * pageSize;
  return {
    items: items.slice(start, start + pageSize),
    totalCount: items.length,
    page,
    pageSize,
    totalPages: Math.max(1, Math.ceil(items.length / pageSize)),
    summary: {
      incomeInCents,
      expenseInCents,
      balanceInCents,
      balanceStatus:
        balanceInCents === 0
          ? "ZERO"
          : balanceInCents > 0
            ? "POSITIVE"
            : "NEGATIVE",
    },
    periodRange: range,
  };
}
