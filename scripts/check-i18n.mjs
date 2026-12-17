// Checks that every UI language has the same keys, plural forms and
// {placeholders} as English. Run: node scripts/check-i18n.mjs
import { LANGUAGES, setLang, t } from "../frontend/i18n.js";
import { readFileSync } from "node:fs";

const src = readFileSync(new URL("../frontend/i18n.js", import.meta.url), "utf8");
const mod = await import("../frontend/i18n.js");
let errors = 0;
const fail = (m) => { console.error("✗ " + m); errors++; };

for (const [l, missing] of Object.entries(mod.missingKeys())) {
  for (const k of missing) fail(`${l}: ${k.startsWith("extra:") ? "unknown key " + k.slice(6) : "missing " + k}`);
}

// Same placeholders in every language, for both plural forms.
const placeholders = (s) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join(",");
const keys = [...src.matchAll(/^\s+"([\w.]+)":/gm)].map((m) => m[1]);
for (const key of new Set(keys)) {
  for (const n of [1, 5]) {
    setLang("en");
    const ref = placeholders(t(key, { n }).replace(/\d+/g, ""));
    for (const l of LANGUAGES) {
      setLang(l);
      const got = placeholders(t(key, { n }).replace(/\d+/g, ""));
      if (got !== ref) fail(`${l}: "${key}" (n=${n}) has {${got}} instead of {${ref}}`);
    }
  }
}

// Every data-i18n* key used in index.html exists.
const html = readFileSync(new URL("../frontend/index.html", import.meta.url), "utf8");
for (const m of html.matchAll(/data-i18n(?:-title|-placeholder)?="([\w.]+)"/g)) {
  if (!keys.includes(m[1])) fail(`index.html uses unknown key ${m[1]}`);
}
// Every t("...") key used in app.js exists.
const js = readFileSync(new URL("../frontend/app.js", import.meta.url), "utf8");
for (const m of js.matchAll(/\bt\(\s*"([\w.]+)"/g)) {
  if (!keys.includes(m[1])) fail(`app.js uses unknown key ${m[1]}`);
}

if (errors) process.exit(1);
console.log(`i18n OK: ${LANGUAGES.join(", ")} · ${new Set(keys).size} keys`);
