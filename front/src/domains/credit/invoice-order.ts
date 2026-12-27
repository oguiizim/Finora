import type { Card, Invoice } from "./api.ts";

export function businessToday(now = new Date()): string {
  const parts = new Intl.DateTimeFormat("en-US", { timeZone: "America/Sao_Paulo", year: "numeric", month: "2-digit", day: "2-digit" }).formatToParts(now);
  const get = (type: string) => parts.find(part => part.type === type)?.value;
  return `${get("year")}-${get("month")}-${get("day")}`;
}

export function orderInvoices(invoices: Invoice[], card: Card, now = new Date()): Invoice[] {
  const parts = new Intl.DateTimeFormat("en-US", { timeZone: "America/Sao_Paulo", year: "numeric", month: "numeric", day: "numeric" }).formatToParts(now);
  const get = (type: string) => Number(parts.find(part => part.type === type)?.value);
  let year = get("year"), month = get("month"), day = get("day");
  const lastDay = new Date(Date.UTC(year, month, 0)).getUTCDate();
  if (day > Math.min(card.closing_day, lastDay)) { month++; if (month === 13) { month = 1; year++; } }
  const current = `${year}-${String(month).padStart(2,"0")}-${String(Math.min(card.closing_day,new Date(Date.UTC(year,month,0)).getUTCDate())).padStart(2,"0")}`;
  return [...invoices].sort((a,b) => {
    const group = (date: string) => date === current ? 0 : date > current ? 1 : 2;
    const left=group(a.closing_date),right=group(b.closing_date);
    return left-right || (left===2 ? b.closing_date.localeCompare(a.closing_date) : a.closing_date.localeCompare(b.closing_date));
  });
}
