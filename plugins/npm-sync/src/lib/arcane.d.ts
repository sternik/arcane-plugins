import type { CommandMethod, Reply } from "./types";

declare global {
  const arcane: {
    call<T>(method: CommandMethod, params?: object, options?: { environments: string[] }): Promise<Reply<T>>;
    document?: Document;
    context?: { pluginId?: string; environments?: { id: string; name: string }[]; target?: string; containerId?: string };
  };
}

export {};
