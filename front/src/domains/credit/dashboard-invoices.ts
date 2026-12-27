import type { Card, Invoice } from "./api.ts";

export type DashboardInvoice = Invoice & { cardName: string };

// Show one invoice per card before advancing to the next invoice of any card.
export function selectDashboardInvoices(groups: { card: Card; invoices: Invoice[] }[], limit = 4): DashboardInvoice[] {
  const byCard = groups.map(({ card, invoices }) => invoices
    .filter(invoice => invoice.total > 0 && (invoice.status === "OPEN" || invoice.balance > 0))
    .sort((a, b) => a.due_date.localeCompare(b.due_date) || a.id - b.id)
    .map(invoice => ({ ...invoice, cardName: card.name })));
  const result: DashboardInvoice[] = [];
  for (let index = 0; result.length < limit; index++) {
    const round = byCard.flatMap(invoices => invoices[index] ? [invoices[index]] : []);
    if (!round.length) break;
    round.sort((a, b) => b.balance - a.balance || a.due_date.localeCompare(b.due_date) || a.card_id - b.card_id || a.id - b.id);
    result.push(...round.slice(0, limit - result.length));
  }
  return result;
}
