package host

// urlPatternShim implements URLPattern after the WHATWG URL Pattern spec:
// a tokenizer shared by the constructor-string parser and the per-component
// pattern parser, which compiles each component to a RegExp the way the
// spec's "generate a regular expression and name list" does. Component
// strings are kept as written (no canonicalization of fixed text beyond
// default-port removal).
const urlPatternShim = `const COMPONENTS = ["protocol", "username", "password", "hostname", "port", "pathname", "search", "hash"];
const SPECIAL = ["http", "https", "ws", "wss", "ftp", "file"];
const DEFAULT_PORT = { http: "80", https: "443", ws: "80", wss: "443", ftp: "21" };

function patternError() {
  const e = new TypeError("Failed to construct URLPattern");
  e.code = "ERR_INVALID_URL_PATTERN";
  return e;
}

const idStart = /[$_\p{ID_Start}]/u;
const idContinue = /[$_‌‍\p{ID_Continue}]/u;

// tokenize returns {type, index, value} tokens; lenient mode turns bad
// syntax into "invalid-char" tokens instead of throwing.
function tokenize(input, lenient) {
  const tokens = [];
  const chars = Array.from(input);
  let i = 0, offset = 0;
  const offsets = [];
  for (const c of chars) { offsets.push(offset); offset += c.length; }
  offsets.push(offset);
  const push = (type, start, end, value) => tokens.push({ type, index: offsets[start], end: offsets[end], value });
  const fail = (start, end) => {
    if (!lenient) throw patternError();
    push("invalid-char", start, end, chars.slice(start, end).join(""));
  };
  while (i < chars.length) {
    const c = chars[i];
    if (c === "*") { push("asterisk", i, i + 1, c); i++; continue; }
    if (c === "+" || c === "?") { push("other-modifier", i, i + 1, c); i++; continue; }
    if (c === "\\") {
      if (i === chars.length - 1) { fail(i, i + 1); i++; continue; }
      push("escaped-char", i, i + 2, chars[i + 1]);
      i += 2;
      continue;
    }
    if (c === "{") { push("open", i, i + 1, c); i++; continue; }
    if (c === "}") { push("close", i, i + 1, c); i++; continue; }
    if (c === ":") {
      let j = i + 1;
      while (j < chars.length && (j === i + 1 ? idStart.test(chars[j]) : idContinue.test(chars[j]))) j++;
      if (j === i + 1) { fail(i, i + 1); i++; continue; }
      push("name", i, j, chars.slice(i + 1, j).join(""));
      i = j;
      continue;
    }
    if (c === "(") {
      let depth = 1, j = i + 1, error = false, value = "";
      while (j < chars.length) {
        const d = chars[j];
        if (!/^[\x00-\x7f]$/.test(d)) { error = true; break; }
        if (j === i + 1 && d === "?") { error = true; break; }
        if (d === "\\") {
          if (j === chars.length - 1 || !/^[\x00-\x7f]$/.test(chars[j + 1])) { error = true; break; }
          value += d + chars[j + 1];
          j += 2;
          continue;
        }
        if (d === ")") {
          depth--;
          if (depth === 0) { j++; break; }
        } else if (d === "(") {
          depth++;
          if (j === chars.length - 1 || chars[j + 1] !== "?") { error = true; break; }
        }
        value += d;
        j++;
      }
      if (error || depth !== 0 || value === "") { fail(i, i + 1); i++; continue; }
      push("regexp", i, j, value);
      i = j;
      continue;
    }
    push("char", i, i + 1, c);
    i++;
  }
  tokens.push({ type: "end", index: input.length, end: input.length, value: "" });
  return tokens;
}

function escapeRegexp(s) {
  return s.replace(/[.+*?^${}()[\]|/\\]/g, "\\$&");
}

// parsePattern turns one component's pattern string into parts.
function parsePattern(input, opts) {
  const tokens = tokenize(input, false);
  const segmentWildcard = "[^" + escapeRegexp(opts.delimiter) + "]+?";
  const parts = [];
  let pending = "";
  let idx = 0;
  let nextNumeric = 0;
  const names = new Set();
  const tryConsume = (type) => (tokens[idx].type === type ? tokens[idx++] : null);
  const tryModifier = () => tryConsume("other-modifier") || tryConsume("asterisk");
  const tryRegexpOrWildcard = () => tryConsume("regexp") || tryConsume("asterisk");
  const consumeText = () => {
    let out = "";
    for (;;) {
      const t = tryConsume("char") || tryConsume("escaped-char");
      if (!t) return out;
      out += t.value;
    }
  };
  const flushPending = () => {
    if (pending === "") return;
    parts.push({ type: "fixed", value: opts.encode(pending), modifier: "" });
    pending = "";
  };
  const addPart = (prefix, nameTok, regexpTok, suffix, modTok) => {
    const modifier = modTok ? modTok.value : "";
    if (!nameTok && !regexpTok && modifier === "") {
      pending += prefix;
      return;
    }
    flushPending();
    if (!nameTok && !regexpTok) {
      if (prefix === "") return;
      parts.push({ type: "fixed", value: opts.encode(prefix), modifier });
      return;
    }
    let value;
    if (!regexpTok) value = segmentWildcard;
    else if (regexpTok.type === "asterisk") value = ".*";
    else value = regexpTok.value;
    let type = "regexp";
    if (value === segmentWildcard) type = "segment-wildcard";
    else if (value === ".*") type = "full-wildcard";
    let name;
    if (nameTok) name = nameTok.value;
    else name = nextNumeric++;
    if (names.has(name)) throw patternError();
    names.add(name);
    parts.push({ type, value, modifier, name, prefix: opts.encode(prefix), suffix: opts.encode(suffix) });
  };
  while (idx < tokens.length) {
    const charTok = tryConsume("char");
    const nameTok = tryConsume("name");
    const regexpTok = nameTok ? tryConsume("regexp") : tryRegexpOrWildcard();
    if (nameTok || regexpTok) {
      let prefix = charTok ? charTok.value : "";
      if (prefix !== "" && prefix !== opts.prefix) {
        pending += prefix;
        prefix = "";
      }
      flushPending();
      addPart(prefix, nameTok, regexpTok, "", tryModifier());
      continue;
    }
    const fixed = charTok || tryConsume("escaped-char");
    if (fixed) {
      pending += fixed.value;
      continue;
    }
    if (tryConsume("open")) {
      const prefix = consumeText();
      const nt = tryConsume("name");
      const rt = nt ? tryConsume("regexp") : tryRegexpOrWildcard();
      const suffix = consumeText();
      if (!tryConsume("close")) throw patternError();
      addPart(prefix, nt, rt, suffix, tryModifier());
      continue;
    }
    flushPending();
    if (!tryConsume("end")) throw patternError();
    break;
  }
  return { parts, segmentWildcard };
}

function compile(input, opts, ignoreCase) {
  const { parts, segmentWildcard } = parsePattern(input, opts);
  let re = "^";
  const names = [];
  let hasRegExpGroups = false;
  for (const part of parts) {
    if (part.type === "fixed") {
      if (part.modifier === "") re += escapeRegexp(part.value);
      else re += "(?:" + escapeRegexp(part.value) + ")" + part.modifier;
      continue;
    }
    names.push(part.name);
    if (part.type === "regexp") hasRegExpGroups = true;
    let value = part.value;
    if (part.type === "segment-wildcard") value = segmentWildcard;
    else if (part.type === "full-wildcard") value = ".*";
    const mod = part.modifier;
    if (part.prefix === "" && part.suffix === "") {
      if (mod === "" || mod === "?") re += "(" + value + ")" + mod;
      else re += "((?:" + value + ")" + mod + ")";
      continue;
    }
    if (mod === "" || mod === "?") {
      re += "(?:" + escapeRegexp(part.prefix) + "(" + value + ")" + escapeRegexp(part.suffix) + ")" + mod;
      continue;
    }
    re += "(?:" + escapeRegexp(part.prefix) + "((?:" + value + ")(?:" + escapeRegexp(part.suffix) + escapeRegexp(part.prefix) +
      "(?:" + value + "))*)" + escapeRegexp(part.suffix) + ")";
    if (mod === "*") re += "?";
  }
  re += "$";
  let regexp;
  try {
    regexp = new RegExp(re, ignoreCase ? "ui" : "u");
  } catch {
    throw patternError();
  }
  return { regexp, names, hasRegExpGroups };
}

const identity = (s) => s;
function optionsFor(component) {
  if (component === "pathname") return { delimiter: "/", prefix: "/", encode: identity };
  if (component === "hostname") return { delimiter: ".", prefix: "", encode: (s) => s.toLowerCase() };
  if (component === "protocol") return { delimiter: "", prefix: "", encode: (s) => s.toLowerCase() };
  return { delimiter: "", prefix: "", encode: identity };
}

// parseConstructorString splits a pattern string into component strings,
// following the spec's state machine over the lenient token stream.
function parseConstructorString(input) {
  const tokens = tokenize(input, true);
  const result = {};
  const text = (a, b) => input.slice(tokens[a].index, tokens[b].index);
  const isChar = (i, c) => tokens[i] && (tokens[i].type === "char" || tokens[i].type === "escaped-char" || tokens[i].type === "invalid-char") && tokens[i].value === c;
  const isNonSpecial = (i, c) => tokens[i] && (tokens[i].type === "char" || tokens[i].type === "invalid-char") && tokens[i].value === c;
  const isSearchPrefix = (i) => {
    if (isNonSpecial(i, "?")) return true;
    if (!tokens[i] || tokens[i].type !== "other-modifier" || tokens[i].value !== "?") return false;
    const prev = tokens[i - 1];
    return !prev || !["name", "regexp", "close", "asterisk"].includes(prev.type);
  };
  let depth = 0;
  // Find the protocol terminator ":" at group depth 0 before any "/", "?" or "#".
  let protoEnd = -1;
  for (let i = 0; i < tokens.length - 1; i++) {
    const t = tokens[i];
    if (t.type === "open") depth++;
    else if (t.type === "close") depth--;
    if (depth > 0) continue;
    if (isChar(i, ":")) { protoEnd = i; break; }
    if (isNonSpecial(i, "/") || isSearchPrefix(i) || isNonSpecial(i, "#")) break;
  }
  let i = 0;
  const set = (component, from, to) => { result[component] = text(from, to); };
  if (protoEnd > 0) {
    set("protocol", 0, protoEnd);
    i = protoEnd + 1;
    if (isNonSpecial(i, "/") && isNonSpecial(i + 1, "/")) {
      i += 2;
      // Authority: up to "/", "?" or "#".
      const authStart = i;
      let end = i;
      depth = 0;
      let atSign = -1;
      while (end < tokens.length - 1) {
        const t = tokens[end];
        if (t.type === "open") depth++;
        else if (t.type === "close") depth--;
        if (depth === 0 && (isNonSpecial(end, "/") || isSearchPrefix(end) || isNonSpecial(end, "#"))) break;
        if (depth === 0 && isChar(end, "@")) atSign = end;
        end++;
      }
      let hostStart = authStart;
      if (atSign !== -1) {
        set("username", authStart, atSign);
        hostStart = atSign + 1;
      }
      let portSep = -1, inBracket = false;
      depth = 0;
      for (let k = hostStart; k < end; k++) {
        const t = tokens[k];
        if (t.type === "open") depth++;
        else if (t.type === "close") depth--;
        if (isChar(k, "[")) inBracket = true;
        if (isChar(k, "]")) inBracket = false;
        if (depth === 0 && !inBracket && isChar(k, ":")) { portSep = k; break; }
      }
      if (portSep === -1) {
        set("hostname", hostStart, end);
      } else {
        set("hostname", hostStart, portSep);
        set("port", portSep + 1, end);
      }
      i = end;
    }
  }
  // Remaining: pathname, then ?search, then #hash.
  const start = i;
  let k = i;
  depth = 0;
  let searchAt = -1, hashAt = -1;
  for (; k < tokens.length - 1; k++) {
    const t = tokens[k];
    if (t.type === "open") depth++;
    else if (t.type === "close") depth--;
    if (depth > 0) continue;
    if (hashAt === -1 && isNonSpecial(k, "#")) { hashAt = k; break; }
    if (searchAt === -1 && isSearchPrefix(k)) searchAt = k;
  }
  const pathEnd = searchAt !== -1 ? searchAt : hashAt !== -1 ? hashAt : tokens.length - 1;
  const hasAuthority = result.hostname !== undefined;
  if (pathEnd > start || (!hasAuthority && result.protocol === undefined)) set("pathname", start, pathEnd);
  if (searchAt !== -1) set("search", searchAt + 1, hashAt !== -1 ? hashAt : tokens.length - 1);
  if (hashAt !== -1) set("hash", hashAt + 1, tokens.length - 1);
  // Defaults the spec's parser fills in when it skips over components.
  if (result.protocol !== undefined && result.hostname === undefined &&
    (result.pathname !== undefined || result.search !== undefined || result.hash !== undefined)) result.hostname = "";
  if (result.hostname !== undefined && result.port === undefined) result.port = "";
  if ((result.search !== undefined || result.hash !== undefined) && result.pathname === undefined && result.protocol !== undefined) {
    result.pathname = isSpecialProtocolPattern(result.protocol) ? "/" : "";
  }
  if (result.hash !== undefined && result.search === undefined && (result.pathname !== undefined || result.protocol !== undefined)) result.search = "";
  return result;
}

function isSpecialProtocolPattern(protocol) {
  try {
    const { regexp } = compile(protocol, optionsFor("protocol"), false);
    return SPECIAL.some((s) => regexp.test(s));
  } catch {
    return false;
  }
}

function urlComponents(url) {
  return {
    protocol: url.protocol.slice(0, -1),
    username: url.username,
    password: url.password,
    hostname: url.hostname,
    port: url.port,
    pathname: url.pathname,
    search: url.search.slice(1),
    hash: url.hash.slice(1),
  };
}

// processInit applies a base URL to an init dictionary (spec "process a
// URLPatternInit"); kind is "pattern" or "url".
function processInit(init, kind) {
  const result = {};
  for (const c of COMPONENTS) if (init[c] !== undefined) result[c] = String(init[c]);
  if (init.baseURL !== undefined) {
    let base;
    try {
      base = new URL(String(init.baseURL));
    } catch {
      if (kind === "pattern") throw patternError();
      return null;
    }
    const b = urlComponents(base);
    const has = (...cs) => cs.some((c) => init[c] !== undefined);
    if (!has("protocol")) result.protocol = b.protocol;
    if (kind !== "pattern" && !has("protocol", "hostname", "port", "username")) result.username = b.username;
    if (kind !== "pattern" && !has("protocol", "hostname", "port", "username", "password")) result.password = b.password;
    if (!has("protocol", "hostname")) result.hostname = b.hostname;
    if (!has("protocol", "hostname", "port")) result.port = b.port;
    if (!has("protocol", "hostname", "port", "pathname")) result.pathname = b.pathname;
    else if (result.pathname !== undefined && !result.pathname.startsWith("/") && !has("protocol", "hostname", "port")) {
      const dir = b.pathname.slice(0, b.pathname.lastIndexOf("/") + 1);
      result.pathname = dir + result.pathname;
    }
    if (!has("protocol", "hostname", "port", "pathname", "search")) result.search = b.search;
    if (!has("protocol", "hostname", "port", "pathname", "search", "hash")) result.hash = b.hash;
  }
  if (result.protocol !== undefined && result.protocol.endsWith(":")) result.protocol = result.protocol.slice(0, -1);
  if (kind === "pattern") {
    if (result.search !== undefined && result.search.startsWith("?")) result.search = result.search.slice(1);
    if (result.hash !== undefined && result.hash.startsWith("#")) result.hash = result.hash.slice(1);
  }
  return result;
}

const kComponents = Symbol("components");
const kRegexps = Symbol("regexps");

class URLPattern {
  constructor(input = {}, baseURL = undefined, options = undefined) {
    if (baseURL !== null && typeof baseURL === "object" && options === undefined) {
      options = baseURL;
      baseURL = undefined;
    }
    const ignoreCase = !!(options && options.ignoreCase);
    let init;
    if (typeof input === "string") {
      init = parseConstructorString(input);
      if (baseURL !== undefined) init.baseURL = baseURL;
      else if (init.protocol === undefined) throw patternError();
    } else {
      if (input === null || typeof input !== "object") throw patternError();
      if (baseURL !== undefined) throw patternError();
      init = input;
    }
    const processed = processInit(init, "pattern");
    for (const c of COMPONENTS) if (processed[c] === undefined) processed[c] = "*";
    const proto = processed.protocol.toLowerCase();
    if (DEFAULT_PORT[proto] !== undefined && processed.port === DEFAULT_PORT[proto]) processed.port = "";
    this[kComponents] = processed;
    this[kRegexps] = {};
    for (const c of COMPONENTS) this[kRegexps][c] = compile(processed[c], optionsFor(c), ignoreCase && c !== "protocol" ? true : ignoreCase);
  }

  test(input = {}, baseURL = undefined) {
    return this.exec(input, baseURL) !== null;
  }

  exec(input = {}, baseURL = undefined) {
    const inputs = [input];
    let values;
    if (typeof input === "string") {
      if (baseURL !== undefined) inputs.push(baseURL);
      let url;
      try {
        url = baseURL === undefined ? new URL(input) : new URL(input, baseURL);
      } catch {
        return null;
      }
      values = urlComponents(url);
    } else {
      if (input === null || typeof input !== "object") return null;
      if (baseURL !== undefined) throw new TypeError("Invalid baseURL");
      values = processInit(input, "url");
      if (values === null) return null;
      for (const c of COMPONENTS) if (values[c] === undefined) values[c] = "";
    }
    const result = { inputs };
    for (const c of COMPONENTS) {
      const { regexp, names } = this[kRegexps][c];
      const m = regexp.exec(values[c]);
      if (!m) return null;
      const groups = {};
      names.forEach((name, i) => { groups[name] = m[i + 1]; });
      result[c] = { input: values[c], groups };
    }
    return result;
  }

  get hasRegExpGroups() {
    return COMPONENTS.some((c) => this[kRegexps][c].hasRegExpGroups);
  }
}
for (const c of COMPONENTS) {
  Object.defineProperty(URLPattern.prototype, c, {
    get() { return this[kComponents][c]; },
    configurable: true,
    enumerable: true,
  });
}

export { URLPattern };
export default { URLPattern };
`

func declareURLPattern() {
	registerJSShim("noderati-internal:urlpattern", urlPatternShim)
}
