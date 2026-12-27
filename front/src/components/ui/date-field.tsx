import { CalendarDays } from "lucide-react";
import { format, parseISO } from "date-fns";
import { ptBR } from "date-fns/locale";
import { useEffect, useRef, useState } from "react";
import { Calendar } from "./calendar.tsx";

export function DateField({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) {
  const [open,setOpen]=useState(false);
  const [input,setInput]=useState(value ? format(parseISO(value),"dd/MM/yyyy") : "");
  const root=useRef<HTMLDivElement>(null);
  const inputRef=useRef<HTMLInputElement>(null);
  useEffect(()=>{ if(value) setInput(format(parseISO(value),"dd/MM/yyyy")); },[value]);
  useEffect(()=>{
    if(!open)return;
    const outside=(event:MouseEvent)=>{if(event.target instanceof Node && !root.current?.contains(event.target))setOpen(false);};
    const escape=(event:KeyboardEvent)=>{if(event.key==="Escape"){event.stopPropagation();setOpen(false);}};
    document.addEventListener("mousedown",outside);document.addEventListener("keydown",escape,true);
    return ()=>{document.removeEventListener("mousedown",outside);document.removeEventListener("keydown",escape,true);};
  },[open]);
  const choose=(day:Date)=>{const iso=format(day,"yyyy-MM-dd");setInput(format(day,"dd/MM/yyyy"));inputRef.current?.setCustomValidity("");onChange(iso);setOpen(false);};
  return <div className="block text-xs font-medium"><label className="mb-1.5 block" htmlFor={`credit-date-${label}`}>{label}</label><div className="relative" ref={root}>
    <input ref={inputRef} id={`credit-date-${label}`} required type="text" inputMode="numeric" autoComplete="off" placeholder="dd/mm/aaaa" maxLength={10} value={input} onChange={event=>{
      const digits=event.target.value.replace(/\D/g,"").slice(0,8);
      const next=digits.length<=2?digits:digits.length<=4?`${digits.slice(0,2)}/${digits.slice(2)}`:`${digits.slice(0,2)}/${digits.slice(2,4)}/${digits.slice(4)}`;
      setInput(next);const m=next.match(/^(\d{2})\/(\d{2})\/(\d{4})$/);
      if(m){const day=new Date(Number(m[3]),Number(m[2])-1,Number(m[1]));if(day.getFullYear()===Number(m[3])&&day.getMonth()===Number(m[2])-1&&day.getDate()===Number(m[1])){event.target.setCustomValidity("");onChange(`${m[3]}-${m[2]}-${m[1]}`);return;}}
      event.target.setCustomValidity("Informe uma data válida no formato dd/mm/aaaa.");onChange("");
    }} className="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2 pr-10 text-sm font-mono-tabular text-slate-900 focus:outline-none focus:ring-2 focus:ring-emerald-600 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-100 dark:focus:ring-amber-400"/>
    <button type="button" aria-label={`Abrir calendário: ${label}`} aria-expanded={open} onClick={()=>setOpen(!open)} className="absolute right-1 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-md text-slate-500 hover:bg-slate-200 dark:hover:bg-zinc-800"><CalendarDays className="size-4"/></button>
    {open&&<div className="absolute bottom-full left-0 z-30 mb-2 w-[17rem] max-w-[calc(100vw-3rem)] rounded-2xl border border-slate-200 bg-white py-3 shadow-xl dark:border-zinc-700 dark:bg-[#181a20]"><Calendar mode="single" locale={ptBR} selected={value?parseISO(value):undefined} defaultMonth={value?parseISO(value):undefined} onSelect={day=>{if(day)choose(day);}} onTodayClick={()=>choose(new Date())}/></div>}
  </div></div>;
}
