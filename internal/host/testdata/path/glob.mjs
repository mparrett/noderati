import path, { join, posix as P } from "node:path";
import pp, { join as pj } from "node:path/posix";
import pw, { join as wj, sep } from "node:path/win32";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const out = [path === require("path"), pp === path.posix, pw === path.win32, require("path/posix") === path.posix, require("node:path/win32") === pw, P === pp, pj("a", "b"), wj("a", "b"), sep, join === path.join];
for (const [p, g] of [["A/B.JS", "a/*.js"], ["a/b.js", "A/*.js"], ["a/B.js", "a/b.js"], ["a/.x", "a/*"], ["a/b/c", "a/**"], ["a\\b.js", "a/*.js"], ["x.ts", "*.{js,ts}"], ["a/b", "a/[!c]"], ["ab", "a?"], ["a/b/c/d.js", "**/d.js"], ["!a", "!a"], ["#a", "#a"]]) out.push(path.matchesGlob(p, g), pw.matchesGlob(p, g));
for (const f of [() => path.join(1), () => path.resolve(null), () => path.format("x"), () => path.matchesGlob("a", 3), () => path.basename("a", 5), () => path.win32.relative({}, "a"), () => path.join("a".repeat(40), 7)]) { try { f(); out.push("noerr"); } catch (e) { out.push(e.code + ": " + e.message); } }
console.log(JSON.stringify(out, null, 0));
