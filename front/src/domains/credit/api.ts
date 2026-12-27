import { apiFetch as request } from "#/domains/transactions/queries.ts";

async function apiFetch<T = unknown>(path: string, init?: RequestInit): Promise<T> {
  try { return await request<T>(path,init); }
  catch (error) {
    const messages: Record<string,string> = {
      "insufficient credit limit": "O cartão não possui limite disponível suficiente.",
      "credit limit below committed amount": "O novo limite não pode ser menor que o valor já comprometido.",
      "invoice is closed": "A fatura deste ciclo já está fechada. Confira a data da compra.",
      "purchase has consolidated payments or invoices": "Esta compra possui fatura fechada ou pagamento registrado. Verifique se é necessário registrar um estorno.",
      "invalid or duplicate payment": "O valor informado excede o saldo ou a chave desta operação já foi usada.",
      "card has existing obligations or billing cycles": "O cartão possui compromissos ou ciclos que impedem esta alteração.",
      "card not found": "Cartão não encontrado ou inativo.",
      "invoice not found": "Fatura não encontrada.",
      "purchase not found": "Compra não encontrada.",
      "payment not found": "Pagamento não encontrado.",
      "payment cannot be changed after a refund": "Esse pagamento não pode ser alterado porque a fatura possui estorno registrado.",
      "category not found": "Categoria não encontrada.",
      "category is required": "Selecione uma categoria.",
      "payment date cannot be in the future": "A data do pagamento não pode estar no futuro.",
    };
    throw new Error(error instanceof Error ? (messages[error.message] ?? error.message) : "Não foi possível concluir a operação.");
  }
}

export type Card = { id: number; name: string; credit_limit: number; closing_day: number; due_day: number; is_active: boolean };
export type CardInput = Pick<Card, "name" | "credit_limit" | "closing_day" | "due_day">;
export type Limit = { total: number; committed: number; available: number };
export type Purchase = { id: number; card_id: number; description: string; total_amount: number; installments: number; purchase_date: string; category_id: number | null; status: "ACTIVE" | "CANCELED" };
export type PurchaseInput = Pick<Purchase, "description" | "total_amount" | "installments" | "purchase_date" | "category_id">;
export type Invoice = { id: number; card_id: number; closing_date: string; due_date: string; status: "OPEN" | "CLOSED" | "PAID"; total: number; paid: number; balance: number };
export type Installment = { id: number; purchase_id: number; invoice_id: number; installment_number: number; amount: number; status: "PENDING" | "PAID" | "CANCELED" };
export type Payment = { id: number; amount: number; payment_date: string };
export type CardPayment = Payment & { invoice_id:number; invoice_due_date:string };

const body = (method: string, data: unknown): RequestInit => ({ method, body: JSON.stringify(data) });
export const listCards = async () => (await apiFetch<{ cards: Card[] }>("/card/all")).cards;
export const saveCard = (data: CardInput, id?: number) => apiFetch<{card: Card}>(id ? `/card/${id}` : "/card/", body(id ? "PUT" : "POST", data));
export const deactivateCard = (id: number) => apiFetch<void>(`/card/${id}`, { method: "DELETE" });
export const deleteCard = (id: number) => apiFetch<void>(`/card/${id}/permanent`, { method: "DELETE" });
export const activateCard = (id: number) => apiFetch<void>(`/card/${id}/activate`, { method: "POST" });
export const getLimit = async (id: number) => (await apiFetch<{limit: Limit}>(`/card/${id}/limit`)).limit;
export const listPurchases = async (id: number) => (await apiFetch<{purchases: Purchase[]}>(`/card/${id}/purchases`)).purchases;
export const savePurchase = (cardId: number, data: PurchaseInput, id?: number) => apiFetch(id ? `/credit-purchase/${id}` : `/card/${cardId}/purchases`, body(id ? "PUT" : "POST", data));
export const cancelPurchase = (id: number) => apiFetch<void>(`/credit-purchase/${id}`, {method:"DELETE"});
export const refundPurchase = (id: number, refund_date: string, idempotency_key: string) => apiFetch(`/credit-purchase/${id}/refund`, body("POST", {refund_date,idempotency_key}));
export const listInvoices = async (id: number) => (await apiFetch<{invoices: Invoice[]}>(`/card/${id}/invoices`)).invoices;
export const listInstallments = async (id: number) => (await apiFetch<{installments: Installment[]}>(`/credit-invoice/${id}/installments`)).installments;
export const listPayments = async (id: number) => (await apiFetch<{payments: Payment[]}>(`/credit-invoice/${id}/payments`)).payments;
export const payInvoice = (id: number, amount: number, payment_date: string, idempotency_key: string) => apiFetch(`/credit-invoice/${id}/payments`, body("POST", {amount,payment_date,idempotency_key}));
export const reopenInvoice = (id:number) => apiFetch<void>(`/credit-invoice/${id}/reopen`,{method:"POST"});
export const listCardPayments = async (id:number) => (await apiFetch<{payments:CardPayment[]}>(`/card/${id}/payments`)).payments;
export const revisePayment = (id:number,amount:number,idempotency_key:string) => apiFetch<void>(`/credit-payment/${id}`,body("PUT",{amount,idempotency_key}));
export const deletePayment = (id:number,idempotency_key:string) => apiFetch<void>(`/credit-payment/${id}`,{method:"DELETE",headers:{"Idempotency-Key":idempotency_key}});
