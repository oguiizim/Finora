import type { TransactionWithCategory } from "./queries.ts";

// Expense recognition and cash flow happen at different moments for credit.
export function financialImpact(t: Pick<TransactionWithCategory, "type" | "status" | "financialRole" | "amountInCents">) {
  if (t.status !== "PAID") return { income: 0, expense: 0, cash: 0 };
  const income = t.type === "INCOME" && t.financialRole === "NORMAL" ? t.amountInCents : 0;
  const expense = t.financialRole === "CREDIT_PURCHASE" ? 0 : t.financialRole === "INVOICE_PAYMENT" && t.type === "INCOME" ? -t.amountInCents : t.type === "EXPENSE" ? t.amountInCents : 0;
  const cash = t.type === "INCOME" ? t.amountInCents : t.financialRole === "CREDIT_PURCHASE" ? 0 : -t.amountInCents;
  return { income, expense, cash };
}
