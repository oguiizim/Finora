import { expect, test } from "bun:test";
import { orderInvoices } from "./invoice-order.ts";

test("fatura do ciclo atual aparece antes de futuras e históricas", () => {
  const card={closing_day:10};
  const invoices=["2027-02-10","2026-12-10","2027-01-10","2026-11-10"].map((closing_date,id)=>({id,closing_date}));
  expect(orderInvoices(invoices,card,new Date("2026-12-05T15:00:00Z")).map(x=>x.closing_date)).toEqual(["2026-12-10","2027-01-10","2027-02-10","2026-11-10"]);
  expect(orderInvoices(invoices,card,new Date("2026-12-11T15:00:00Z"))[0].closing_date).toBe("2027-01-10");
});
test("fechamento ajusta dia 31 em fevereiro bissexto", () => {
  const invoices=[{closing_date:"2024-03-31"},{closing_date:"2024-02-29"}];
  expect(orderInvoices(invoices,{closing_day:31},new Date("2024-02-29T15:00:00Z"))[0].closing_date).toBe("2024-02-29");
});
test("fechamento ajustado em fevereiro muda de ciclo apenas no dia seguinte", () => {
  const invoices = [{closing_date:"2025-03-31"}, {closing_date:"2025-02-28"}];
  expect(orderInvoices(invoices, {closing_day:31}, new Date("2025-02-28T15:00:00Z"))[0].closing_date).toBe("2025-02-28");
  expect(orderInvoices(invoices, {closing_day:31}, new Date("2025-03-01T15:00:00Z"))[0].closing_date).toBe("2025-03-31");
});
test("virada do ano respeita a data de São Paulo", () => {
  const invoices = [{closing_date:"2027-01-31"}, {closing_date:"2026-12-31"}];
  expect(orderInvoices(invoices, {closing_day:31}, new Date("2027-01-01T02:59:59Z"))[0].closing_date).toBe("2026-12-31");
  expect(orderInvoices(invoices, {closing_day:31}, new Date("2027-01-01T03:00:00Z"))[0].closing_date).toBe("2027-01-31");
});
