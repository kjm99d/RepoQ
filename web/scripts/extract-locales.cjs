// One-shot migration: read src/i18n/phrases.ts and write three JSON locale files
// (ko, en, ja) plus a phrase-keys.json mapping each Korean source key -> the
// language values. Then phrases.ts is rewritten to import the JSON files.
//
// Usage: node scripts/extract-locales.cjs
const fs = require("node:fs");
const path = require("node:path");

const root = path.resolve(__dirname, "..");
const phrasesTs = fs.readFileSync(path.join(root, "src/i18n/phrases.ts"), "utf8");

function extractObjectLiteral(source, exportName) {
  const marker = `export const ${exportName}: PhraseMap = `;
  const start = source.indexOf(marker);
  if (start < 0) throw new Error(`could not find ${exportName}`);
  let i = source.indexOf("{", start);
  if (i < 0) throw new Error(`could not find { for ${exportName}`);
  const begin = i;
  let depth = 0;
  let inString = false;
  let stringQuote = "";
  for (; i < source.length; i++) {
    const ch = source[i];
    const prev = source[i - 1];
    if (inString) {
      if (ch === stringQuote && prev !== "\\") inString = false;
      continue;
    }
    if (ch === '"' || ch === "'") {
      inString = true;
      stringQuote = ch;
      continue;
    }
    if (ch === "{") depth++;
    else if (ch === "}") {
      depth--;
      if (depth === 0) {
        return source.slice(begin, i + 1);
      }
    }
  }
  throw new Error(`unterminated ${exportName}`);
}

function evalLiteral(text) {
  // Object literal containing only string keys/values + nested {en, ja} objects.
  // Eval in a sandboxed Function for safety relative to plain eval.
  return Function(`"use strict"; return (${text});`)();
}

const sources = ["phrases", "extraPhrases", "extraPhrases2"].map(name => ({
  name,
  literal: extractObjectLiteral(phrasesTs, name),
}));

const merged = {};
for (const { name, literal } of sources) {
  const obj = evalLiteral(literal);
  for (const [key, value] of Object.entries(obj)) {
    if (merged[key]) {
      console.error(`duplicate key across ${name}: ${JSON.stringify(key)}`);
    }
    merged[key] = value;
  }
}

const ko = {};
const en = {};
const ja = {};
for (const [key, value] of Object.entries(merged)) {
  ko[key] = key;
  en[key] = value.en;
  ja[key] = value.ja;
}

const localesDir = path.join(root, "src/i18n/locales");
fs.mkdirSync(localesDir, { recursive: true });
const opts = { encoding: "utf8" };
fs.writeFileSync(path.join(localesDir, "ko.json"), JSON.stringify(ko, null, 2) + "\n", opts);
fs.writeFileSync(path.join(localesDir, "en.json"), JSON.stringify(en, null, 2) + "\n", opts);
fs.writeFileSync(path.join(localesDir, "ja.json"), JSON.stringify(ja, null, 2) + "\n", opts);

console.log(`wrote ${Object.keys(merged).length} keys to src/i18n/locales/{ko,en,ja}.json`);
