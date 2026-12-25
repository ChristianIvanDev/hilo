export interface Tramo {
  id: string; padre?: string; nombre: string; servicio: string; clase: string;
  inicio: number; fin: number; datos?: Record<string, string>; error?: boolean; mensaje?: string;
  nivel: number; propio: number; suelto?: boolean;
}
export interface Parte { tramo: string; de: number; a: number }
export interface Hallazgo { regla: string; servicio: string; titulo: string; detalle: string; costo: number; tramos: string[] }
export interface Traza { id: string; tramos: Tramo[]; camino: Parte[]; hallazgos: Hallazgo[]; total: number; normal?: number }
