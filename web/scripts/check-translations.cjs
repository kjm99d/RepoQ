#!/usr/bin/env node
// Verify that every key in src/i18n/locales/ko.json has a matching entry in
// en.json and ja.json. Run as part of `prebuild` so missing translations fail
// the build instead of silently falling back to the Korean source string.
//
// Supports both flat keys (Korean-source-of-truth phrases at the top level)
// and nested semantic-key namespaces (e.g. "auth.login.title"). Each leaf is
// flattened into a dot-joined path before comparison so flat and nested
// shapes can coexist in the same JSON file.
const fs = require("node:fs");
const path = require("node:path");

const localesDir = path.resolve(__dirname, "..", "src", "i18n", "locales");
const ko = JSON.parse(fs.readFileSync(path.join(localesDir, "ko.json"), "utf8"));
const en = JSON.parse(fs.readFileSync(path.join(localesDir, "en.json"), "utf8"));
const ja = JSON.parse(fs.readFileSync(path.join(localesDir, "ja.json"), "utf8"));

function flatten(obj) {
  const out = new Map();
  function walk(node, prefix) {
    if (typeof node === "string") {
      out.set(prefix, node);
      return;
    }
    if (node && typeof node === "object") {
      for (const [key, value] of Object.entries(node)) {
        const next = prefix === "" ? key : `${prefix}.${key}`;
        walk(value, next);
      }
    }
  }
  walk(obj, "");
  return out;
}

const koFlat = flatten(ko);
const enFlat = flatten(en);
const jaFlat = flatten(ja);

const missing = { en: [], ja: [] };
const extras = { en: [], ja: [] };

for (const key of koFlat.keys()) {
  const enValue = enFlat.get(key);
  if (typeof enValue !== "string" || enValue.length === 0) missing.en.push(key);
  const jaValue = jaFlat.get(key);
  if (typeof jaValue !== "string" || jaValue.length === 0) missing.ja.push(key);
}
for (const key of enFlat.keys()) {
  if (!koFlat.has(key)) extras.en.push(key);
}
for (const key of jaFlat.keys()) {
  if (!koFlat.has(key)) extras.ja.push(key);
}

let failed = false;
function report(label, list, fatal) {
  if (list.length === 0) return;
  if (fatal) failed = true;
  const head = fatal ? `error: ${label}` : `warn: ${label}`;
  process.stderr.write(`${head} (${list.length})\n`);
  for (const key of list.slice(0, 20)) {
    process.stderr.write(`  - ${JSON.stringify(key)}\n`);
  }
  if (list.length > 20) process.stderr.write(`  ... ${list.length - 20} more\n`);
}

report("missing en translations", missing.en, true);
report("missing ja translations", missing.ja, true);
report("extra en keys not in ko", extras.en, false);
report("extra ja keys not in ko", extras.ja, false);

if (failed) {
  process.exit(1);
}
process.stdout.write(`check-translations: ok (${koFlat.size} keys)\n`);
