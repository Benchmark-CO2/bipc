export type TUnknownModuleCategory =
  | "fundação"
  | "estrutura"
  | "vedação"
  | "cobertura"
  | "revestimento/acabamento"
  | "instalações";

export interface TUnknownModuleMaterial {
  name: string;
  unit: string;
  quantity: number;
}

export interface TUnknownModule {
  id: string;
  user_id: string;
  categories: TUnknownModuleCategory[];
  name: string;
  description?: string;
  references?: string[];
  created_at?: string;
  updated_at?: string;
}

export interface TUnknownModuleOccurrence {
  id: string;
  option_id: string;
  unknown_module_id: string;
  user_id: string;
  floor_ids: string[];
  materials: TUnknownModuleMaterial[];
  created_at?: string;
  updated_at?: string;
  unknown_module?: TUnknownModule;
}

export interface CreateUnknownModulePayload {
  categories: TUnknownModuleCategory[];
  name: string;
  description?: string;
  references?: string[];
  floor_ids?: string[];
  materials: TUnknownModuleMaterial[];
}

export interface ApplyUnknownModulePayload {
  unknown_module_id: string;
  floor_ids?: string[];
  materials: TUnknownModuleMaterial[];
}

export type UnknownModuleSubmitPayload =
  | CreateUnknownModulePayload
  | ApplyUnknownModulePayload;

export interface CreateUnknownModuleResponse {
  unknown_module: TUnknownModule;
  occurrence: TUnknownModuleOccurrence;
}