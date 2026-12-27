import { test, expect } from "bun:test";
import { apiFetch } from "./queries.ts";
import { clearSession, getSession, saveSession } from "#/lib/auth.ts";

test("requisições simultâneas renovam cookies apenas uma vez", async () => {
  const oldFetch=globalThis.fetch, oldWindow=globalThis.window;
  globalThis.window={dispatchEvent:()=>true};
  saveSession({user:{id:1,name:"User",active:true}});
  let refreshed=false,refreshes=0;
  globalThis.fetch=async (url,init)=>{
    expect(init.credentials).toBe("include");
    if(String(url).endsWith("/auth/refresh")) { refreshes++; await new Promise(resolve=>setTimeout(resolve,10));refreshed=true;return Response.json({user:{id:1,name:"User",active:true}}); }
    return refreshed ? Response.json({user:{id:1,name:"User",active:true},ok:true}) : new Response("{}",{status:401});
  };
  try { await Promise.all([apiFetch("/card/all"),apiFetch("/transaction/all"),apiFetch("/recurring-expense/all")]);expect(refreshes).toBe(1);expect(getSession()?.user.id).toBe(1); }
  finally {clearSession();globalThis.fetch=oldFetch;globalThis.window=oldWindow;}
});
test("falha temporária na renovação não apaga a sessão", async () => {
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;globalThis.window={dispatchEvent:()=>true};saveSession({user:{id:1,name:"User",active:true}});
 globalThis.fetch=async url=>new Response("{}",{status:String(url).endsWith("/auth/refresh")?503:401});
 try {await expect(apiFetch("/card/all")).rejects.toThrow();expect(getSession()?.user.id).toBe(1);}
 finally {clearSession();globalThis.fetch=oldFetch;globalThis.window=oldWindow;}
});

test("refresh rejeitado encerra a sessão", async () => {
 const oldFetch=globalThis.fetch,oldWindow=globalThis.window;globalThis.window={dispatchEvent:()=>true};saveSession({user:{id:1,name:"User",active:true}});
 globalThis.fetch=async()=>new Response('{}',{status:401});
 try {await expect(apiFetch('/card/all')).rejects.toThrow();expect(getSession()).toBeNull();}
 finally {clearSession();globalThis.fetch=oldFetch;globalThis.window=oldWindow;}
});
