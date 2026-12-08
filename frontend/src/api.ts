import * as service from "../bindings/pastewin/clipboardservice";
import { Events } from "@wailsio/runtime";

export interface Entry {
  sourceKey?: string;
  sourceName?: string;
  id: number;
  text: string;
  preview: string;
  characters: number;
  createdAt: number;
  updatedAt: number;
  pinned: boolean;
  hasImage: boolean;
  imageWidth: number;
  imageHeight: number;
  imageBytes: number;
  previewImage?: string;
}
export interface Page {
  entries: Entry[];
  total: number;
  all: number;
  pinned: number;
}
export interface Status {
  paused: boolean;
  hotkey: string;
  hotkeyError: string;
  databasePath: string;
  canPaste: boolean;
}
export interface UpdateResult {
  status: string;
  version: string;
  tag: string;
}
export interface HistorySettings {
  retentionDays: number;
  usedBytes: number;
}
export interface Bootstrap {
  language: string;
  status: Status;
  page: Page;
}
export const preview =
  import.meta.env.DEV &&
  new URLSearchParams(location.search).get("preview") === "1";

declare global {
  interface Window {
    __PASTEWIN_BOOTSTRAP__?: Bootstrap;
  }
}

function readBootstrap(): Bootstrap | null {
  if (preview || typeof window === "undefined") return null;
  const data = window.__PASTEWIN_BOOTSTRAP__;
  if (!data) return null;
  delete window.__PASTEWIN_BOOTSTRAP__;
  return {
    ...data,
    page: { ...data.page, entries: data.page.entries ?? [] },
  };
}

export const bootstrap: Bootstrap | null = readBootstrap();

export const imageURL = (entry: Entry, thumbnail = false) =>
  preview
    ? entry.previewImage
    : `/history-image/${entry.id}/${thumbnail ? "thumbnail" : "image"}.png`;

interface API {
  HistorySettings(): Promise<HistorySettings>;
  ExpiredCount(days: number): Promise<number>;
  SetRetentionDays(days: number): Promise<void>;
  CheckForUpdates(): Promise<UpdateResult>;
  OpenUpdateRelease(tag: string): Promise<void>;
  Language(): Promise<string>;
  SetLanguage(language: string): Promise<void>;
  List(query: string, pinned: boolean, offset: number): Promise<Page>;
  Get(id: number): Promise<Entry>;
  Pin(id: number, pinned: boolean): Promise<void>;
  Delete(id: number): Promise<void>;
  ClearUnpinned(): Promise<void>;
  Copy(id: number): Promise<void>;
  CopyImage(id: number): Promise<void>;
  Paste(id: number): Promise<void>;
  PasteImage(id: number): Promise<void>;
  SetPaused(paused: boolean): Promise<void>;
  AutoStart(): Promise<boolean>;
  SetAutoStart(enabled: boolean): Promise<boolean>;
  Status(): Promise<Status>;
  Hide(): Promise<void>;
  Quit(): Promise<void>;
}
// Keep the Wails runtime and generated bindings in the same static module graph.
// Splitting both into dynamic entry chunks creates a runtime initialisation cycle.
const backend: Promise<API> = preview
  ? import("./preview").then((m) => m.demo)
  : Promise.resolve({
      ...service,
      async List(query: string, pinned: boolean, offset: number) {
        const result = await service.List(query, pinned, offset);
        return { ...result, entries: result.entries ?? [] };
      },
    });
export async function api<K extends keyof API>(
  method: K,
  ...args: Parameters<API[K]>
): Promise<Awaited<ReturnType<API[K]>>> {
  const service = await backend;
  return (service[method] as (...a: Parameters<API[K]>) => ReturnType<API[K]>)(
    ...args,
  ) as Awaited<ReturnType<API[K]>>;
}
export async function listen(
  name: string,
  callback: (data: unknown) => void,
): Promise<() => void> {
  if (preview) {
    const fn = (e: Event) => callback((e as CustomEvent).detail);
    window.addEventListener(name, fn);
    return () => window.removeEventListener(name, fn);
  }
  return Events.On(name, (e) => callback(e.data));
}
