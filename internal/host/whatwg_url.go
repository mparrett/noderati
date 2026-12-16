package host

// whatwgURLShim is the global URL and URLSearchParams: spec parsing and
// setters come from github.com/nlnwa/whatwg-url through
// noderati-internal:url; this layer caches the component record, keeps
// searchParams live in both directions, and adds Node's errors,
// toStringTags and blob object URLs.
const whatwgURLShim = `import * as native from "noderati-internal:url";

const HREF = 0, ORIGIN = 1, PROTOCOL = 2, USERNAME = 3, PASSWORD = 4, HOST = 5, HOSTNAME = 6, PORT = 7, PATHNAME = 8, SEARCH = 9, HASH = 10;
const kRecord = Symbol("kRecord");
const kParams = Symbol("kParams");
const kList = Symbol("kList");
const kURL = Symbol("kURL");

function nodeError(Ctor, code, message) {
  const e = new Ctor(message);
  e.code = code;
  return e;
}
function invalidURL(input, base) {
  const e = nodeError(TypeError, "ERR_INVALID_URL", "Invalid URL");
  e.input = input;
  if (base !== undefined) e.base = base;
  return e;
}
function missingArgs(name) {
  return nodeError(TypeError, "ERR_MISSING_ARGS", "The \"" + name + "\" argument must be specified");
}
function receiver(obj) {
  if (obj === null || typeof obj !== "object" || !(kRecord in obj)) throw new TypeError("Receiver must be an instance of class URL");
  return obj[kRecord];
}

// application/x-www-form-urlencoded serializer and parser.
const encoder = new TextEncoder();
const decoder = new TextDecoder();
function formEncode(s) {
  let out = "";
  for (const b of encoder.encode(s)) {
    if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5a) || (b >= 0x61 && b <= 0x7a) || b === 0x2a || b === 0x2d || b === 0x2e || b === 0x5f) {
      out += String.fromCharCode(b);
    } else if (b === 0x20) {
      out += "+";
    } else {
      out += "%" + (b < 16 ? "0" : "") + b.toString(16).toUpperCase();
    }
  }
  return out;
}
function percentDecode(s) {
  const bytes = encoder.encode(s.replace(/\+/g, " "));
  const out = [];
  for (let i = 0; i < bytes.length; i++) {
    const b = bytes[i];
    if (b === 0x25 && i + 2 < bytes.length) {
      const h = parseInt(String.fromCharCode(bytes[i + 1], bytes[i + 2]), 16);
      if (/^[0-9a-fA-F]{2}$/.test(String.fromCharCode(bytes[i + 1], bytes[i + 2]))) {
        out.push(h);
        i += 2;
        continue;
      }
    }
    out.push(b);
  }
  return decoder.decode(new Uint8Array(out));
}
function parseQuery(query) {
  const list = [];
  if (query === "") return list;
  for (const seq of query.split("&")) {
    if (seq === "") continue;
    const eq = seq.indexOf("=");
    const name = eq === -1 ? seq : seq.slice(0, eq);
    const value = eq === -1 ? "" : seq.slice(eq + 1);
    list.push([percentDecode(name), percentDecode(value)]);
  }
  return list;
}
function toUSVString(v) {
  return String(v).toWellFormed ? String(v).toWellFormed() : String(v);
}

class URLSearchParams {
  constructor(init = undefined) {
    this[kList] = [];
    this[kURL] = null;
    Object.defineProperty(this, kList, { enumerable: false });
    Object.defineProperty(this, kURL, { enumerable: false });
    if (init === undefined || init === null) return;
    if (typeof init === "object" || typeof init === "function") {
      if (typeof init[Symbol.iterator] === "function") {
        for (const pair of init) {
          if (pair === null || (typeof pair !== "object" && typeof pair !== "function") || typeof pair[Symbol.iterator] !== "function") {
            throw nodeError(TypeError, "ERR_INVALID_TUPLE", "Each query pair must be an iterable [name, value] tuple");
          }
          const items = Array.from(pair);
          if (items.length !== 2) throw nodeError(TypeError, "ERR_INVALID_TUPLE", "Each query pair must be an iterable [name, value] tuple");
          this[kList].push([toUSVString(items[0]), toUSVString(items[1])]);
        }
      } else {
        for (const key of Reflect.ownKeys(init)) {
          if (typeof key !== "string" || !Object.prototype.propertyIsEnumerable.call(init, key)) continue;
          this[kList].push([toUSVString(key), toUSVString(init[key])]);
        }
      }
      return;
    }
    let s = toUSVString(init);
    if (s[0] === "?") s = s.slice(1);
    this[kList] = parseQuery(s);
  }
  get size() { return this[kList].length; }
  append(name, value) {
    if (arguments.length < 2) throw missingArgs(arguments.length === 0 ? "name" : "value");
    this[kList].push([toUSVString(name), toUSVString(value)]);
    updateSearchParams(this);
  }
  delete(name, value = undefined) {
    if (arguments.length < 1) throw missingArgs("name");
    name = toUSVString(name);
    if (value !== undefined) {
      value = toUSVString(value);
      this[kList] = this[kList].filter(([n, v]) => !(n === name && v === value));
    } else {
      this[kList] = this[kList].filter(([n]) => n !== name);
    }
    updateSearchParams(this);
  }
  get(name) {
    if (arguments.length < 1) throw missingArgs("name");
    name = toUSVString(name);
    const hit = this[kList].find(([n]) => n === name);
    return hit ? hit[1] : null;
  }
  getAll(name) {
    if (arguments.length < 1) throw missingArgs("name");
    name = toUSVString(name);
    return this[kList].filter(([n]) => n === name).map(([, v]) => v);
  }
  has(name, value = undefined) {
    if (arguments.length < 1) throw missingArgs("name");
    name = toUSVString(name);
    if (value !== undefined) {
      value = toUSVString(value);
      return this[kList].some(([n, v]) => n === name && v === value);
    }
    return this[kList].some(([n]) => n === name);
  }
  set(name, value) {
    if (arguments.length < 2) throw missingArgs(arguments.length === 0 ? "name" : "value");
    name = toUSVString(name);
    value = toUSVString(value);
    const list = [];
    let found = false;
    for (const pair of this[kList]) {
      if (pair[0] !== name) list.push(pair);
      else if (!found) {
        found = true;
        list.push([name, value]);
      }
    }
    if (!found) list.push([name, value]);
    this[kList] = list;
    updateSearchParams(this);
  }
  sort() {
    const keyed = this[kList].map((pair, i) => [pair, i]);
    keyed.sort((a, b) => {
      const x = a[0][0], y = b[0][0];
      if (x === y) return a[1] - b[1];
      const n = Math.min(x.length, y.length);
      for (let i = 0; i < n; i++) {
        const d = x.charCodeAt(i) - y.charCodeAt(i);
        if (d !== 0) return d;
      }
      return x.length - y.length || a[1] - b[1];
    });
    this[kList] = keyed.map(([pair]) => pair);
    updateSearchParams(this);
  }
  forEach(callback, thisArg = undefined) {
    if (typeof callback !== "function") {
      throw nodeError(TypeError, "ERR_INVALID_ARG_TYPE", "The \"callback\" argument must be of type function. Received " + (callback === undefined ? "undefined" : typeof callback));
    }
    for (let i = 0; i < this[kList].length; i++) {
      const [n, v] = this[kList][i];
      callback.call(thisArg, v, n, this);
    }
  }
  keys() { return makeIterator(this, (p) => p[0]); }
  values() { return makeIterator(this, (p) => p[1]); }
  entries() { return makeIterator(this, (p) => [p[0], p[1]]); }
  toString() {
    return this[kList].map(([n, v]) => formEncode(n) + "=" + formEncode(v)).join("&");
  }
}
// Writes a URL-linked URLSearchParams back to its URL's query; an empty
// list removes the "?" entirely.
function updateSearchParams(params) {
  const url = params[kURL];
  if (!url) return;
  url[kRecord] = native.set(url, url[kRecord][HREF], "search", params.toString());
}
Object.defineProperty(URLSearchParams.prototype, Symbol.iterator, { value: URLSearchParams.prototype.entries, writable: true, configurable: true });
Object.defineProperty(URLSearchParams.prototype, Symbol.toStringTag, { value: "URLSearchParams", configurable: true });

const iteratorProto = Object.create(Object.getPrototypeOf(Object.getPrototypeOf([][Symbol.iterator]())));
Object.defineProperty(iteratorProto, Symbol.toStringTag, { value: "URLSearchParams Iterator", configurable: true });
function makeIterator(params, pick) {
  let index = 0;
  const it = Object.create(iteratorProto);
  it.next = function next() {
    const list = params[kList];
    if (index >= list.length) return { value: undefined, done: true };
    return { value: pick(list[index++]), done: false };
  };
  Object.defineProperty(it, "next", { enumerable: false });
  return it;
}

class URL {
  constructor(input, base = undefined) {
    if (arguments.length === 0) throw missingArgs("url");
    input = toUSVString(input);
    if (base !== undefined) base = toUSVString(base);
    const record = native.parse(this, input, base);
    if (record === null) throw invalidURL(input, base);
    Object.defineProperty(this, kRecord, { value: record, writable: true });
    Object.defineProperty(this, kParams, { value: null, writable: true });
  }
  static canParse(input, base = undefined) {
    if (arguments.length === 0) throw missingArgs("url");
    return native.parse(null, toUSVString(input), base === undefined ? undefined : toUSVString(base)) !== null;
  }
  static parse(input, base = undefined) {
    if (arguments.length === 0) throw missingArgs("url");
    try {
      return new URL(input, base);
    } catch {
      return null;
    }
  }
  static createObjectURL(obj) {
    if (!(obj instanceof Blob)) {
      throw nodeError(TypeError, "ERR_INVALID_ARG_TYPE", "The \"obj\" argument must be an instance of Blob. Received " + typeof obj);
    }
    const id = "blob:nodedata:" + randomUUID();
    blobURLs.set(id, obj);
    return id;
  }
  static revokeObjectURL(url) {
    if (arguments.length === 0) throw missingArgs("url");
    blobURLs.delete(String(url));
  }
  get href() { return receiver(this)[HREF]; }
  set href(value) {
    receiver(this);
    value = toUSVString(value);
    const record = native.parse(this, value, undefined);
    if (record === null) throw invalidURL(value);
    this[kRecord] = record;
    if (this[kParams]) this[kParams][kList] = parseQuery(record[SEARCH].slice(1));
  }
  get origin() { return receiver(this)[ORIGIN]; }
  get protocol() { return receiver(this)[PROTOCOL]; }
  set protocol(v) { setComponent(this, "protocol", v); }
  get username() { return receiver(this)[USERNAME]; }
  set username(v) { setComponent(this, "username", v); }
  get password() { return receiver(this)[PASSWORD]; }
  set password(v) { setComponent(this, "password", v); }
  get host() { return receiver(this)[HOST]; }
  set host(v) { setComponent(this, "host", v); }
  get hostname() { return receiver(this)[HOSTNAME]; }
  set hostname(v) { setComponent(this, "hostname", v); }
  get port() { return receiver(this)[PORT]; }
  set port(v) { setComponent(this, "port", v); }
  get pathname() { return receiver(this)[PATHNAME]; }
  set pathname(v) { setComponent(this, "pathname", v); }
  get search() { return receiver(this)[SEARCH]; }
  set search(v) {
    setComponent(this, "search", v);
    if (this[kParams]) this[kParams][kList] = parseQuery(this[kRecord][SEARCH].slice(1));
  }
  get searchParams() {
    receiver(this);
    if (!this[kParams]) {
      const params = new URLSearchParams(this[kRecord][SEARCH].slice(1));
      params[kURL] = this;
      this[kParams] = params;
    }
    return this[kParams];
  }
  get hash() { return receiver(this)[HASH]; }
  set hash(v) { setComponent(this, "hash", v); }
  toString() { return receiver(this)[HREF]; }
  toJSON() { return receiver(this)[HREF]; }
}
function setComponent(url, name, value) {
  const record = receiver(url);
  const next = native.set(url, record[HREF], name, toUSVString(value));
  if (next !== null) url[kRecord] = next;
}
Object.defineProperty(URL.prototype, Symbol.toStringTag, { value: "URL", configurable: true });
for (const name of ["href", "origin", "protocol", "username", "password", "host", "hostname", "port", "pathname", "search", "searchParams", "hash", "toString", "toJSON"]) {
  const d = Object.getOwnPropertyDescriptor(URL.prototype, name);
  d.enumerable = name !== "toString" && name !== "toJSON";
  Object.defineProperty(URL.prototype, name, d);
}
for (const name of ["canParse", "parse", "createObjectURL", "revokeObjectURL"]) {
  Object.defineProperty(URL, name, { value: URL[name], enumerable: true, writable: true, configurable: true });
}

const blobURLs = new Map();
function randomUUID() {
  const c = globalThis.crypto;
  if (c && typeof c.randomUUID === "function") return c.randomUUID();
  const hex = [];
  for (let i = 0; i < 16; i++) hex.push(Math.floor(Math.random() * 256));
  hex[6] = (hex[6] & 0x0f) | 0x40;
  hex[8] = (hex[8] & 0x3f) | 0x80;
  const h = hex.map((b) => b.toString(16).padStart(2, "0")).join("");
  return h.slice(0, 8) + "-" + h.slice(8, 12) + "-" + h.slice(12, 16) + "-" + h.slice(16, 20) + "-" + h.slice(20);
}
// buffer.resolveObjectURL, as Node's: the URL's pathname must be
// "nodedata:<id>"; anything else (or an invalid URL) is undefined.
function resolveObjectURL(url) {
  url = ` + "`${url}`" + `;
  let parsed;
  try { parsed = new URL(url); } catch { return undefined; }
  const split = parsed.pathname.split(":");
  if (split.length !== 2 || split[0] !== "nodedata") return undefined;
  return blobURLs.get("blob:nodedata:" + split[1]);
}

export { URL, URLSearchParams, resolveObjectURL };
`
