import { test, expect } from "bun:test";
import { buildDashboardAnalytics } from "./calculations.ts";
import { resolvePeriodRange } from "../transactions/calculations.ts";

test("dashboard separa despesa de cartão, pagamento e estorno", () => {
  const date = new Date(2026, 11, 17);
  const tx = (id, type, amountInCents, financialRole, status = "PAID") => ({ id, type, amountInCents, financialRole, status, description: id, date: "2026-12-17", categoryId: "1", categoryName: "Geral", categoryColor: "#000000", categoryIcon: "tag", createdAt: date, updatedAt: date });
  const data = buildDashboardAnalytics({ allTransactions: [
    tx("salario", "INCOME", 1000, "NORMAL"),
    tx("direto", "EXPENSE", 100, "NORMAL"),
    tx("compra", "EXPENSE", 600, "CREDIT_PURCHASE"),
    tx("pagamento", "EXPENSE", 200, "INVOICE_PAYMENT"),
    tx("estorno", "INCOME", 100, "CREDIT_PURCHASE"),
    tx("cancelada", "EXPENSE", 300, "CREDIT_PURCHASE", "CANCELLED"),
  ], periodRange: resolvePeriodRange("THIS_MONTH", undefined, undefined, date), monthsIntervalCount: 1, referenceDate: date });
  expect(data.cards.incomeInCents).toBe(1000);
  expect(data.cards.expenseInCents).toBe(300);
  expect(data.cards.balanceInCents).toBe(800);
  expect(data.cards.totalBalanceInCents).toBe(800);
  expect(data.monthlyChart.points[0].balanceInCents).toBe(800);
});

test("compra no cartão aparece apenas na busca por sua categoria", () => {
 const date=new Date(2026,11,17); const item={id:"compra",type:"EXPENSE",amountInCents:600,financialRole:"CREDIT_PURCHASE",status:"PAID",description:"Compra",date:"2026-12-17",categoryId:"1",categoryName:"Mercado",categoryColor:"#000",categoryIcon:"tag",createdAt:date,updatedAt:date};
 const args={allTransactions:[item],periodRange:resolvePeriodRange("THIS_MONTH",undefined,undefined,date),monthsIntervalCount:1,referenceDate:date};
 expect(buildDashboardAnalytics(args).recentTransactions).toHaveLength(0);
 expect(buildDashboardAnalytics({...args,categoryId:"1"}).recentTransactions.map(t=>t.id)).toContain("compra");
});

test("categoria de cartão contabiliza pagamento sem duplicar compras", () => {
 const date=new Date(2026,11,17), base={type:"EXPENSE",status:"PAID",date:"2026-12-17",categoryId:"1",categoryName:"Cartão",categoryColor:"#000",categoryIcon:"tag",createdAt:date,updatedAt:date};
 const payment={...base,id:"pay",description:"Fatura",financialRole:"INVOICE_PAYMENT",amountInCents:20000};
 const input={allTransactions:[payment],periodRange:resolvePeriodRange("THIS_MONTH",undefined,undefined,date),monthsIntervalCount:1,referenceDate:date,categoryId:"1"};
 const one=buildDashboardAnalytics(input);expect(one.categoryWeeklyAnalysis.totalExpenseInCents).toBe(20000);
 const purchase={...base,id:"buy",description:"Compra",financialRole:"CREDIT_PURCHASE",amountInCents:60000};
 const mixed=buildDashboardAnalytics({...input,allTransactions:[payment,purchase]});expect(mixed.categoryWeeklyAnalysis.totalExpenseInCents).toBe(60000);expect(mixed.categoryWeeklyAnalysis.invoicePaymentsInCents).toBe(20000);expect(mixed.categoryWeeklyAnalysis.invoicePaymentsExcluded).toBe(true);
});
