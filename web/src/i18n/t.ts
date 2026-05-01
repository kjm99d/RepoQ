import { useMemo } from "react";
import { type AppLanguage, enLocale, jaLocale, koLocale } from "./phrases";
import { useI18n } from "./useI18n";

export type TOptions = {
  count?: number;
  defaultValue?: string;
  [variable: string]: unknown;
};

export type TFunction = (key: string, options?: TOptions) => string;

type LocaleNode = string | { [key: string]: LocaleNode };
type LocaleTree = { [key: string]: LocaleNode };

const trees: Record<AppLanguage, LocaleTree> = {
  ko: koLocale as unknown as LocaleTree,
  en: enLocale as unknown as LocaleTree,
  ja: jaLocale as unknown as LocaleTree
};

const interpolate = /\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g;
const warned = new Set<string>();

function lookup(tree: LocaleTree, key: string): string | undefined {
  const segments = key.split(".");
  let cursor: LocaleNode | undefined = tree;
  for (const segment of segments) {
    if (cursor === undefined || typeof cursor === "string") return undefined;
    cursor = cursor[segment];
  }
  return typeof cursor === "string" ? cursor : undefined;
}

function format(template: string, options?: TOptions): string {
  if (!options) return template;
  return template.replace(interpolate, (match, name: string) => {
    const value = options[name];
    if (value === undefined || value === null) return match;
    return String(value);
  });
}

function pluralKey(key: string, count: number): string {
  return count === 1 ? `${key}_one` : `${key}_other`;
}

function isDev(): boolean {
  const meta = import.meta as { env?: { DEV?: boolean } };
  return meta.env?.DEV === true;
}

function warnMissing(lang: AppLanguage, key: string): void {
  if (!isDev()) return;
  const tag = `${lang}:${key}`;
  if (warned.has(tag)) return;
  warned.add(tag);
  // eslint-disable-next-line no-console
  console.warn(`[i18n] missing key for ${lang}: ${key}`);
}

export function translateKey(lang: AppLanguage, key: string, options?: TOptions): string {
  const tree = trees[lang];
  let resolvedKey = key;
  let template: string | undefined;

  if (options && typeof options.count === "number") {
    const pluralized = pluralKey(key, options.count);
    template = lookup(tree, pluralized);
    if (template !== undefined) resolvedKey = pluralized;
  }
  if (template === undefined) {
    template = lookup(tree, key);
  }

  if (template === undefined && lang !== "ko") {
    template = lookup(trees.ko, resolvedKey);
    if (template === undefined && resolvedKey !== key) {
      template = lookup(trees.ko, key);
    }
  }

  if (template === undefined) {
    warnMissing(lang, key);
    if (options?.defaultValue !== undefined) return format(options.defaultValue, options);
    return key;
  }

  return format(template, options);
}

export function makeT(lang: AppLanguage): TFunction {
  return (key, options) => translateKey(lang, key, options);
}

export function useT(): TFunction {
  const { lang } = useI18n();
  return useMemo(() => makeT(lang), [lang]);
}
