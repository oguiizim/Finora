export function apiBase(production: boolean, developmentUrl?: string): string {
  return production ? "/api" : (developmentUrl || "http://localhost:8080/api");
}
