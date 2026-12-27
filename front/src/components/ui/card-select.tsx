import { Check, ChevronDown, CreditCard } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { Card } from "#/domains/credit/api.ts";

export function CardSelect({ value, onChange, cards, disabled, id = "tx-card", emptyLabel = "Sem cartão" }: { value: string; onChange: (value: string) => void; cards: Card[]; disabled: boolean; id?: string; emptyLabel?: string }) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const selected = cards.find(card => String(card.id) === value);
  useEffect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => { if (event.target instanceof Node && !root.current?.contains(event.target)) setOpen(false); };
    const escape = (event: KeyboardEvent) => { if (event.key === "Escape") { event.stopPropagation(); setOpen(false); } };
    document.addEventListener("mousedown", outside);
    document.addEventListener("keydown", escape, true);
    return () => { document.removeEventListener("mousedown", outside); document.removeEventListener("keydown", escape, true); };
  }, [open]);
  return <div ref={root} className="relative">
    <button id={id} type="button" disabled={disabled} aria-haspopup="listbox" aria-expanded={open} aria-controls={`${id}-options`} onClick={() => setOpen(!open)} className="flex min-h-11 w-full items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-3.5 text-left text-sm text-slate-900 hover:border-emerald-300 focus:outline-none focus:ring-2 focus:ring-emerald-600 disabled:opacity-50 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-100 dark:hover:border-amber-400/60 dark:focus:ring-amber-400">
      <span className="flex min-w-0 items-center gap-2.5"><CreditCard className="size-4 shrink-0 text-slate-500 dark:text-zinc-400"/><span className="truncate">{selected?.name ?? emptyLabel}</span></span><ChevronDown className={`size-4 shrink-0 text-slate-500 transition-transform ${open ? "rotate-180" : ""}`}/>
    </button>
    {open && <div id={`${id}-options`} role="listbox" aria-label="Cartão de crédito" className="absolute bottom-full z-30 mb-2 max-h-56 w-full overflow-y-auto rounded-xl border border-slate-200 bg-white p-1.5 shadow-xl dark:border-zinc-700 dark:bg-[#181a20]">
      {[{ id: "", name: emptyLabel }, ...cards.map(card => ({ id: String(card.id), name: card.name }))].map(option => <button key={option.id} type="button" role="option" aria-selected={value === option.id} onClick={() => { onChange(option.id); setOpen(false); }} className={`flex min-h-10 w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-sm ${value === option.id ? "bg-emerald-50 font-semibold text-emerald-800 dark:bg-amber-400/10 dark:text-amber-300" : "text-slate-600 hover:bg-slate-50 dark:text-zinc-300 dark:hover:bg-zinc-800"}`}><CreditCard className="size-4 shrink-0"/><span className="truncate">{option.name}</span>{value === option.id && <Check className="ml-auto size-4"/>}</button>)}
    </div>}
  </div>;
}
