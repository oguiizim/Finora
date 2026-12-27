import { expect, test } from "bun:test";
import { activateCard, payInvoice, savePurchase } from "./api.ts";

test("envia compra e pagamento autenticados, em centavos e com idempotência", async () => {
  const previousFetch = globalThis.fetch;
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), init });
    return new Response(JSON.stringify({ ok: true }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  try {
    await savePurchase(7, { description: "Mercado", total_amount: 12345, installments: 3, purchase_date: "2026-12-17", category_id: 1 });
    await payInvoice(9, 4000, "2026-12-17", "payment-key");
    await activateCard(7);
    expect(calls[0].url).toEndWith("/card/7/purchases");
    expect(calls[0].init.credentials).toBe("include");
    expect(calls[0].init.headers.has("Authorization")).toBe(false);
    expect(JSON.parse(calls[0].init.body).total_amount).toBe(12345);
    expect(calls[1].url).toEndWith("/credit-invoice/9/payments");
    expect(JSON.parse(calls[1].init.body)).toEqual({ amount: 4000, payment_date: "2026-12-17", idempotency_key: "payment-key" });
    expect(calls[2].url).toEndWith("/card/7/activate");
    expect(calls[2].init.method).toBe("POST");
  } finally {
    globalThis.fetch = previousFetch;
  }
});
