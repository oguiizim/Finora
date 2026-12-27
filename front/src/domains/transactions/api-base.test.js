import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { apiBase } from "./api-base.ts";

test("produção usa a API do mesmo domínio, independentemente da URL de desenvolvimento", () => {
  expect(apiBase(true, "https://finoraback.vercel.app/api")).toBe("/api");
  expect(apiBase(false, "http://localhost:8080/api")).toBe("http://localhost:8080/api");
  expect(apiBase(false)).toBe("http://localhost:8080/api");
});

test("a rota da API vem antes da rota da aplicação na configuração Vercel", () => {
  const config = JSON.parse(readFileSync(new URL("../../../vercel.json", import.meta.url), "utf8"));
  expect(config.rewrites[0]).toEqual({ source: "/api/:path(.*)", destination: "https://finoraback.vercel.app/api/:path" });
  expect(config.rewrites[1].destination).toBe("/index.html");
});
