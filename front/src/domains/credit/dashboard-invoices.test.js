import { expect, test } from "bun:test";
import { selectDashboardInvoices } from "./dashboard-invoices.ts";

const group = (id, values) => ({ card: { id, name: `Cartão ${id}` }, invoices: values.map(([balance, date, total = balance], index) => ({ id: id * 10 + index, card_id: id, balance, total, due_date: date, status: "OPEN" })) });

test("prioriza uma fatura de cada cartão e depois a segunda mais cara", () => {
  const result = selectDashboardInvoices([
    group(1, [[100, "2026-01-10"], [500, "2026-02-10"]]),
    group(2, [[200, "2026-01-10"], [600, "2026-02-10"]]),
    group(3, [[300, "2026-01-10"], [400, "2026-02-10"]]),
  ]);
  expect(result.map(x => [x.card_id, x.balance])).toEqual([[3, 300], [2, 200], [1, 100], [2, 600]]);
});

test("mais de quatro cartões: exibe as quatro primeiras faturas mais caras", () => {
  const result = selectDashboardInvoices([1, 2, 3, 4, 5].map(id => group(id, [[id * 100, "2026-01-10"]])));
  expect(result.map(x => x.card_id)).toEqual([5, 4, 3, 2]);
});

test("ignora faturas vazias e cartões sem faturas", () => {
  expect(selectDashboardInvoices([group(1, [[0, "2026-01-10", 0]]), group(2, [])])).toEqual([]);
});

test("ordena as faturas de cada cartão por vencimento antes de distribuir", () => {
  const result = selectDashboardInvoices([group(1, [[800, "2026-02-10"], [100, "2026-01-10"]]), group(2, [[50, "2026-01-10"]])]);
  expect(result.map(x => x.balance)).toEqual([100, 50, 800]);
});
