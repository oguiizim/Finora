import { apiFetch } from "#/domains/transactions/queries.ts";

export type Frequency =
  "WEEKLY" | "MONTHLY" | "QUARTERLY" | "SEMIANNUAL" | "YEARLY";
export type RecurringExpense = {
  id: string;
  name: string;
  amount: number;
  category_id?: number | null;
  card_id?: number | null;
  installments?: number | null;
  paid_installments?: number;
  frequency: Frequency;
  start_date: string;
  end_date?: string | null;
  status: "ACTIVE" | "INACTIVE";
};
export type Projection = {
  monthly_income_average: number;
  months_used: number;
  has_income_history: boolean;
  active_recurring_count: number;
  months: {
    month: string;
    monthly_income_average: number;
    recurring_total: number;
    invoice_total: number;
    remaining_after_recurring: number;
    occurrences: { id: string; name: string; amount: number; date: string }[];
  }[];
};
export async function listRecurring() {
  const r = await apiFetch<{ recurring_expenses: any[] }>(
    "/recurring-expense/all",
  );
  return r.recurring_expenses.map((x): RecurringExpense => ({
    ...x,
    id: String(x.id),
    start_date: String(x.start_date).slice(0, 10),
    end_date: x.end_date ? String(x.end_date).slice(0, 10) : null,
  }));
}
export async function saveRecurring(
  data: Omit<RecurringExpense, "id"> & { id?: string },
) {
  const payload = {
    ...data,
    start_date: `${data.start_date}T12:00:00Z`,
    end_date: data.end_date ? `${data.end_date}T12:00:00Z` : null,
  };
  const r = await apiFetch<any>(
    data.id ? `/recurring-expense/${data.id}` : "/recurring-expense/",
    { method: data.id ? "PUT" : "POST", body: JSON.stringify(payload) },
  );
  return r.recurring_expense;
}
export async function removeRecurring(id: string) {
  return apiFetch<void>(`/recurring-expense/${id}`, { method: "DELETE" });
}
function normalizeProjection(projection: any): Projection {
  const income =
    Number(
      projection.monthly_income_average ?? projection.historical_average,
    ) || 0;
  return {
    ...projection,
    monthly_income_average: income,
    has_income_history: Boolean(
      projection.has_income_history ?? projection.has_expense_history,
    ),
    months: (projection.months ?? []).map((month: any) => {
      const average =
        Number(month.monthly_income_average ?? month.historical_average) ||
        income;
      const recurring = Number(month.recurring_total) || 0;
      return {
        ...month,
        monthly_income_average: average,
        recurring_total: recurring,
        remaining_after_recurring: Number.isFinite(
          Number(month.remaining_after_recurring),
        )
          ? Number(month.remaining_after_recurring)
          : average - recurring,
      };
    }),
  };
}
export async function getProjection(months = 12) {
  const r = await apiFetch<{ projection: any }>(
    `/recurring-expense/projection?months=${months}`,
  );
  return normalizeProjection(r.projection);
}
export async function simulateRecurring(
  data: {
    name: string;
    amount: number;
    frequency: Frequency;
    start_date: string;
    end_date?: string | null;
  },
  months = 12,
) {
  const r = await apiFetch<{ projection: any }>(
    `/recurring-expense/simulate?months=${months}`,
    {
      method: "POST",
      body: JSON.stringify({
        ...data,
        status: "ACTIVE",
        start_date: `${data.start_date}T12:00:00Z`,
        end_date: data.end_date ? `${data.end_date}T12:00:00Z` : null,
      }),
    },
  );
  return normalizeProjection(r.projection);
}

export type PendingOccurrence = {
  id: number;
  name: string;
  amount: number;
  category_id: number | null;
  date: string;
  installment_number?: number;
  installments?: number;
};
export async function listPendingRecurring() {
  const r = await apiFetch<{ occurrences: PendingOccurrence[] }>(
    "/recurring-expense/pending",
  );
  return r.occurrences;
}
export async function payRecurring(
  item: PendingOccurrence,
  categoryId?: string,
) {
  await apiFetch<void>(`/recurring-expense/${item.id}/pay`, {
    method: "POST",
    body: JSON.stringify({
      occurrence_date: item.date,
      category_id: categoryId ? Number(categoryId) : null,
    }),
  });
}

export type CardBillingError = { id:number; name:string; date:string; message:string };
export async function listCardBillingErrors() {
  await apiFetch<void>("/recurring-expense/process-card-due", { method: "POST" });
  return (await apiFetch<{errors:CardBillingError[]}>("/recurring-expense/card-errors")).errors;
}
