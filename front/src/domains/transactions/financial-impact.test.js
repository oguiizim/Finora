import { test, expect } from "bun:test";
import { financialImpact } from "./financial-impact.ts";

test("compra no cartão é não altera o caixa antes do pagamento", () => {
  expect(financialImpact({ type: "EXPENSE", status: "PAID", financialRole: "CREDIT_PURCHASE", amountInCents: 600 })).toEqual({ income: 0, expense: 0, cash: 0 });
});
test("pagamento parcial afeta o caixa e registra a despesa", () => {
  expect(financialImpact({ type: "EXPENSE", status: "PAID", financialRole: "INVOICE_PAYMENT", amountInCents: 200 })).toEqual({ income: 0, expense: 200, cash: -200 });
});
test("estorno recebido afeta o caixa sem contar como receita", () => {
  expect(financialImpact({ type: "INCOME", status: "PAID", financialRole: "CREDIT_PURCHASE", amountInCents: 100 })).toEqual({ income: 0, expense: 0, cash: 100 });
});
test("lançamentos cancelados não entram nos totais", () => {
  expect(financialImpact({ type: "EXPENSE", status: "CANCELLED", financialRole: "CREDIT_PURCHASE", amountInCents: 600 })).toEqual({ income: 0, expense: 0, cash: 0 });
});

test("redução de pagamento estorna despesa e caixa sem criar receita", () => {
  expect(financialImpact({ type:"INCOME",status:"PAID",financialRole:"INVOICE_PAYMENT",amountInCents:50 })).toEqual({income:0,expense:-50,cash:50});
});
