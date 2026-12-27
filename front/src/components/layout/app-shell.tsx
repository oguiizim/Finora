import { Link, useRouterState } from "@tanstack/react-router";
import {
  FolderKanban,
  LayoutDashboard,
  ListOrdered,
  Repeat2,
  ChartNoAxesCombined,
  CreditCard,
  LogOut,
  Monitor,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Settings,
  Sun,
} from "lucide-react";
import type React from "react";
import { useState } from "react";
import { QuickTransactionModal } from "#/components/transactions/quick-transaction-modal.tsx";
import { useAppUI } from "#/components/ui/theme-provider.tsx";
import { useAuth } from "#/components/auth/auth-provider.tsx";

export function AppShell({ children }: { children: React.ReactNode }) {
  const { theme, resolvedTheme, setTheme, openQuickTransaction, showToast } = useAppUI();
  const { session, signOut } = useAuth();
  const routerState = useRouterState();
  const currentPath = routerState.location.pathname;
  const [isSidebarCollapsed, setIsSidebarCollapsed] = useState(false);
  const [isMobileSidebarOpen, setIsMobileSidebarOpen] = useState(false);
  const [isMobileSidebarClosing, setIsMobileSidebarClosing] = useState(false);

  const navItems = [
    { to: "/", label: "Dashboard", icon: LayoutDashboard },
    { to: "/lancamentos", label: "Lançamentos", icon: ListOrdered },
    { to: "/categorias", label: "Categorias", icon: FolderKanban },
    { to: "/cartoes", label: "Cartões", icon: CreditCard },
    { to: "/recorrentes", label: "Recorrentes", icon: Repeat2 },
    { to: "/simulacao", label: "Planejamento", icon: ChartNoAxesCombined },
    { to: "/configuracoes", label: "Configurações", icon: Settings },
  ] as const;

  const toggleQuickTheme = () => {
    setTheme(resolvedTheme === "dark" ? "light" : "dark");
  };

  const openMobileSidebar = () => {
    setIsMobileSidebarClosing(false);
    setIsMobileSidebarOpen(true);
  };

  const closeMobileSidebar = () => {
    setIsMobileSidebarClosing(true);
    window.setTimeout(() => {
      setIsMobileSidebarOpen(false);
      setIsMobileSidebarClosing(false);
    }, 220);
  };

  return (
    <div className="min-h-screen flex bg-slate-50 dark:bg-[#0a0b0e] text-slate-900 dark:text-zinc-100">
      {/* Desktop Sidebar */}
      <aside
        className={`hidden md:flex md:w-64 md:flex-col md:fixed md:inset-y-0 bg-white dark:bg-[#101217] border-r border-slate-200/90 dark:border-zinc-800/90 z-30 transition-transform duration-200 ease-out ${
          isSidebarCollapsed ? "md:-translate-x-full" : "md:translate-x-0"
        }`}
      >
        <div className="h-16 px-6 flex items-center justify-between border-b border-slate-200/80 dark:border-zinc-800/80">
          <Link
            to="/"
            className="text-lg font-bold tracking-tight text-slate-900 dark:text-white flex items-center gap-2.5"
          >
            <span className="w-7 h-7 rounded-lg bg-emerald-600 dark:bg-amber-400 text-white dark:text-zinc-950 flex items-center justify-center font-mono-tabular font-bold text-sm">
              R$
            </span>
            <span>Finora</span>
          </Link>
          <button
            type="button"
            onClick={() => setIsSidebarCollapsed(true)}
            className="-mr-2 inline-flex size-9 items-center justify-center rounded-lg text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-900 dark:text-zinc-400 dark:hover:bg-zinc-900 dark:hover:text-white"
            aria-label="Ocultar menu lateral"
            title="Ocultar menu lateral"
          >
            <PanelLeftClose className="size-4" />
          </button>
        </div>

        {/* Navigation Links */}
        <nav className="flex-1 px-3 py-4 space-y-1 overflow-y-auto">
          {navItems.map((item) => {
            const Icon = item.icon;
            const isActive =
              item.to === "/"
                ? currentPath === "/"
                : currentPath.startsWith(item.to);
            return (
              <Link
                key={item.to}
                to={item.to}
                className={`min-h-[42px] px-3.5 py-2.5 rounded-xl flex items-center gap-3 text-sm font-medium transition-colors ${
                  isActive
                    ? "bg-emerald-600/10 text-emerald-700 dark:bg-amber-400/15 dark:text-amber-300 font-semibold"
                    : "text-slate-600 dark:text-zinc-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100/80 dark:hover:bg-zinc-900/70"
                }`}
              >
                <Icon className="w-4 h-4 shrink-0" />
                <span className="truncate">{item.label}</span>
              </Link>
            );
          })}
        </nav>

        {/* Theme Switcher Footer */}
        <div className="p-4 border-t border-slate-200/80 dark:border-zinc-800/80">
          <div className="mb-3 flex items-center justify-between gap-2 px-1">
            <span className="truncate text-xs font-semibold text-slate-700 dark:text-zinc-200">
              {session?.user.name}
            </span>
            <button
              type="button"
              onClick={() => void signOut().catch(() => showToast("Não foi possível sair. Confira a conexão e tente novamente.", "error"))}
              title="Sair"
              aria-label="Sair"
              className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 hover:text-red-600 dark:hover:bg-zinc-900"
            >
              <LogOut className="size-4" />
            </button>
          </div>
          <div className="grid grid-cols-3 gap-1 p-1 rounded-xl bg-slate-100 dark:bg-zinc-900 border border-slate-200 dark:border-zinc-800">
            <button
              type="button"
              onClick={() => setTheme("light")}
              className={`min-h-[34px] rounded-lg flex items-center justify-center gap-1.5 text-xs font-medium transition-colors ${
                theme === "light"
                  ? "bg-white text-slate-900 shadow-2xs"
                  : "text-slate-500 dark:text-zinc-400 hover:text-slate-900 dark:hover:text-white"
              }`}
              title="Tema Claro"
            >
              <Sun className="w-3.5 h-3.5" />
              <span>Claro</span>
            </button>
            <button
              type="button"
              onClick={() => setTheme("dark")}
              className={`min-h-[34px] rounded-lg flex items-center justify-center gap-1.5 text-xs font-medium transition-colors ${
                theme === "dark"
                  ? "bg-zinc-800 text-amber-300 shadow-2xs"
                  : "text-slate-500 dark:text-zinc-400 hover:text-slate-900 dark:hover:text-white"
              }`}
              title="Tema Escuro"
            >
              <Moon className="w-3.5 h-3.5" />
              <span>Escuro</span>
            </button>
            <button
              type="button"
              onClick={() => setTheme("system")}
              className={`min-h-[34px] rounded-lg flex items-center justify-center gap-1.5 text-xs font-medium transition-colors ${
                theme === "system"
                  ? "bg-white dark:bg-zinc-800 text-slate-900 dark:text-white shadow-2xs"
                  : "text-slate-500 dark:text-zinc-400 hover:text-slate-900 dark:hover:text-white"
              }`}
              title="Seguir sistema"
            >
              <Monitor className="w-3.5 h-3.5" />
              <span>Sistema</span>
            </button>
          </div>
        </div>
      </aside>

      {isSidebarCollapsed && (
        <button
          type="button"
          onClick={() => setIsSidebarCollapsed(false)}
          className="hidden md:inline-flex fixed top-3 left-3 z-30 size-10 items-center justify-center rounded-xl border border-slate-200 bg-white text-slate-600 shadow-sm transition-colors hover:bg-slate-100 hover:text-slate-900 dark:border-zinc-800 dark:bg-[#101217] dark:text-zinc-300 dark:hover:bg-zinc-900 dark:hover:text-white"
          aria-label="Mostrar menu lateral"
          title="Mostrar menu lateral"
        >
          <PanelLeftOpen className="size-4" />
        </button>
      )}

      {isMobileSidebarOpen && (
        <div
          className={`mobile-sidebar-backdrop fixed inset-0 z-50 md:hidden ${
            isMobileSidebarClosing ? "mobile-sidebar-backdrop--closing" : ""
          }`}
        >
          <button
            type="button"
            className="absolute inset-0 bg-black/55 backdrop-blur-[1px]"
            onClick={closeMobileSidebar}
            aria-label="Fechar menu lateral"
          />
          <aside
            className={`mobile-sidebar-panel relative flex h-full w-[min(18rem,86vw)] flex-col border-r border-slate-200/90 bg-white shadow-2xl dark:border-zinc-800/90 dark:bg-[#101217] ${
              isMobileSidebarClosing ? "mobile-sidebar-panel--closing" : ""
            }`}
          >
            <div className="flex h-16 items-center justify-between border-b border-slate-200/80 px-5 dark:border-zinc-800/80">
              <Link
                to="/"
                onClick={closeMobileSidebar}
                className="flex items-center gap-2.5 text-lg font-bold tracking-tight text-slate-900 dark:text-white"
              >
                <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-600 font-mono-tabular text-sm font-bold text-white dark:bg-amber-400 dark:text-zinc-950">
                  R$
                </span>
                <span>Finora</span>
              </Link>
              <button
                type="button"
                onClick={closeMobileSidebar}
                className="inline-flex min-h-10 min-w-10 items-center justify-center rounded-lg text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-900 dark:text-zinc-400 dark:hover:bg-zinc-900 dark:hover:text-white"
                aria-label="Fechar menu lateral"
              >
                <PanelLeftClose className="size-4" />
              </button>
            </div>

            <nav className="flex-1 space-y-1 overflow-y-auto px-3 py-4" aria-label="Navegação principal">
              {navItems.map((item) => {
                const Icon = item.icon;
                const isActive =
                  item.to === "/"
                    ? currentPath === "/"
                    : currentPath.startsWith(item.to);
                return (
                  <Link
                    key={item.to}
                    to={item.to}
                    onClick={closeMobileSidebar}
                    className={`flex min-h-12 items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm font-medium transition-colors ${
                      isActive
                        ? "bg-emerald-600/10 font-semibold text-emerald-700 dark:bg-amber-400/15 dark:text-amber-300"
                        : "text-slate-600 hover:bg-slate-100/80 hover:text-slate-900 dark:text-zinc-400 dark:hover:bg-zinc-900/70 dark:hover:text-white"
                    }`}
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    <span>{item.label}</span>
                  </Link>
                );
              })}
            </nav>

            <div className="border-t border-slate-200/80 p-4 dark:border-zinc-800/80">
              <div className="mb-3 flex items-center justify-between gap-2 px-1">
                <span className="truncate text-xs font-semibold text-slate-700 dark:text-zinc-200">
                  {session?.user.name}
                </span>
                <button
                  type="button"
                  onClick={() => void signOut().catch(() => showToast("Não foi possível sair. Confira a conexão e tente novamente.", "error"))}
                  title="Sair"
                  aria-label="Sair"
                  className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 hover:text-red-600 dark:hover:bg-zinc-900"
                >
                  <LogOut className="size-4" />
                </button>
              </div>
              <div className="grid grid-cols-3 gap-1 rounded-xl border border-slate-200 bg-slate-100 p-1 dark:border-zinc-800 dark:bg-zinc-900">
                <button type="button" onClick={() => setTheme("light")} className={`min-h-10 rounded-lg text-xs font-medium ${theme === "light" ? "bg-white text-slate-900 shadow-2xs" : "text-slate-500 dark:text-zinc-400"}`}>
                  Claro
                </button>
                <button type="button" onClick={() => setTheme("dark")} className={`min-h-10 rounded-lg text-xs font-medium ${theme === "dark" ? "bg-zinc-800 text-amber-300 shadow-2xs" : "text-slate-500 dark:text-zinc-400"}`}>
                  Escuro
                </button>
                <button type="button" onClick={() => setTheme("system")} className={`min-h-10 rounded-lg text-xs font-medium ${theme === "system" ? "bg-white text-slate-900 shadow-2xs dark:bg-zinc-800 dark:text-white" : "text-slate-500 dark:text-zinc-400"}`}>
                  Sistema
                </button>
              </div>
            </div>
          </aside>
        </div>
      )}

      {/* Main Content Area */}
      <div
        className={`flex-1 flex flex-col min-w-0 transition-[padding] duration-200 ease-out ${
          isSidebarCollapsed ? "md:pl-0" : "md:pl-64"
        }`}
      >
        {/* Mobile Top App Bar (compact 54px, obeying 15% sticky cap) */}
        <header className="md:hidden sticky top-0 z-30 h-14 px-4 bg-white/90 dark:bg-[#101217]/90 backdrop-blur-md border-b border-slate-200/80 dark:border-zinc-800/80 flex items-center justify-between">
          <div className="flex min-w-0 items-center gap-2">
            <button
              type="button"
              onClick={openMobileSidebar}
              className="flex min-h-[38px] min-w-[38px] items-center justify-center rounded-lg border border-slate-200 bg-slate-100 text-slate-700 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300"
              aria-label="Abrir menu lateral"
            >
              <PanelLeftOpen className="h-4 w-4" />
            </button>
            <Link
              to="/"
              className="flex items-center gap-2 truncate text-base font-bold tracking-tight text-slate-900 dark:text-white"
            >
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-emerald-600 font-mono-tabular text-xs font-bold text-white dark:bg-amber-400 dark:text-zinc-950">
                R$
              </span>
              <span>Finora</span>
            </Link>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={toggleQuickTheme}
              className="min-w-[38px] min-h-[38px] rounded-lg bg-slate-100 dark:bg-zinc-900 border border-slate-200 dark:border-zinc-800 flex items-center justify-center text-slate-700 dark:text-zinc-300"
              aria-label="Alternar tema claro/escuro"
            >
              {resolvedTheme === "dark" ? (
                <Sun className="w-4 h-4 text-amber-400" />
              ) : (
                <Moon className="w-4 h-4 text-slate-700" />
              )}
            </button>
            <button
              type="button"
              onClick={() => void signOut().catch(() => showToast("Não foi possível sair. Confira a conexão e tente novamente.", "error"))}
              className="min-w-[38px] min-h-[38px] rounded-lg bg-slate-100 dark:bg-zinc-900 border border-slate-200 dark:border-zinc-800 flex items-center justify-center text-slate-500 hover:text-red-600 dark:text-zinc-300"
              aria-label="Sair"
              title="Sair"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </header>

        {/* Page Viewport */}
        <main
          className={`flex-1 w-full max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-5 pb-8 md:pb-10 ${currentPath === "/" ? "dashboard-scrollbar-hidden" : ""}`}
        >
          {children}
        </main>
      </div>

      {/* Mobile Bottom Navigation Bar */}
      <nav
        aria-label="Navegação principal mobile"
        className="hidden"
      >
        <div className="grid grid-cols-5 items-center h-16 px-1">
          <Link
            to="/"
            className={`min-h-[44px] flex flex-col items-center justify-center gap-0.5 ${
              currentPath === "/"
                ? "text-emerald-600 dark:text-amber-400 font-semibold"
                : "text-slate-500 dark:text-zinc-400"
            }`}
          >
            <LayoutDashboard className="w-5 h-5" />
            <span className="text-[10px] tracking-tight">Dashboard</span>
          </Link>

          <Link
            to="/lancamentos"
            className={`min-h-[44px] flex flex-col items-center justify-center gap-0.5 ${
              currentPath.startsWith("/lancamentos")
                ? "text-emerald-600 dark:text-amber-400 font-semibold"
                : "text-slate-500 dark:text-zinc-400"
            }`}
          >
            <ListOrdered className="w-5 h-5" />
            <span className="text-[10px] tracking-tight">Extrato</span>
          </Link>

          <div className="flex items-center justify-center">
            <button
              type="button"
              onClick={() => openQuickTransaction("EXPENSE")}
              className="w-12 h-12 rounded-2xl bg-emerald-600 dark:bg-amber-400 text-white dark:text-zinc-950 shadow-md flex items-center justify-center active:scale-95 transition-transform"
              aria-label="Novo gasto rápido"
            >
              <Plus className="w-6 h-6 stroke-[2.5]" />
            </button>
          </div>

          <Link
            to="/categorias"
            className={`min-h-[44px] flex flex-col items-center justify-center gap-0.5 ${
              currentPath.startsWith("/categorias")
                ? "text-emerald-600 dark:text-amber-400 font-semibold"
                : "text-slate-500 dark:text-zinc-400"
            }`}
          >
            <FolderKanban className="w-5 h-5" />
            <span className="text-[10px] tracking-tight">Categorias</span>
          </Link>

          <Link
            to="/configuracoes"
            className={`min-h-[44px] flex flex-col items-center justify-center gap-0.5 ${
              currentPath.startsWith("/configuracoes")
                ? "text-emerald-600 dark:text-amber-400 font-semibold"
                : "text-slate-500 dark:text-zinc-400"
            }`}
          >
            <Settings className="w-5 h-5" />
            <span className="text-[10px] tracking-tight">Ajustes</span>
          </Link>
        </div>
      </nav>

      {/* Global Quick Transaction Modal / Mobile Bottom Sheet */}
      <QuickTransactionModal />
    </div>
  );
}
