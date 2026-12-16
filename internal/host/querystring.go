package host

import "github.com/nooga/paserati/pkg/driver"

// node:querystring, following Node's lib/querystring.js: repeated keys
// collect into arrays, "+" decodes to a space, malformed escapes fall back
// to unescapeBuffer, and stringify uses Node's escape table (unreserved
// characters plus !'()* stay literal).
const querystringShim = `import { Buffer } from "node:buffer";

const noEscape = new Int8Array(128);
for (const c of "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~!'()*") noEscape[c.charCodeAt(0)] = 1;
const hexTable = [];
for (let i = 0; i < 256; i++) hexTable.push("%" + (i < 16 ? "0" : "") + i.toString(16).toUpperCase());

function uriError() {
  const err = new URIError("URI malformed");
  err.code = "ERR_INVALID_URI";
  return err;
}

function encodeStr(str) {
  const len = str.length;
  if (len === 0) return "";
  let out = "";
  let lastPos = 0;
  for (let i = 0; i < len; i++) {
    let c = str.charCodeAt(i);
    if (c < 0x80) {
      if (noEscape[c] === 1) continue;
      if (lastPos < i) out += str.slice(lastPos, i);
      lastPos = i + 1;
      out += hexTable[c];
      continue;
    }
    if (lastPos < i) out += str.slice(lastPos, i);
    if (c < 0x800) {
      lastPos = i + 1;
      out += hexTable[0xc0 | (c >> 6)] + hexTable[0x80 | (c & 0x3f)];
      continue;
    }
    if (c < 0xd800 || c >= 0xe000) {
      lastPos = i + 1;
      out += hexTable[0xe0 | (c >> 12)] + hexTable[0x80 | ((c >> 6) & 0x3f)] + hexTable[0x80 | (c & 0x3f)];
      continue;
    }
    ++i;
    if (i >= len) throw uriError();
    const c2 = str.charCodeAt(i) & 0x3ff;
    lastPos = i + 1;
    c = 0x10000 + (((c & 0x3ff) << 10) | c2);
    out += hexTable[0xf0 | (c >> 18)] + hexTable[0x80 | ((c >> 12) & 0x3f)] + hexTable[0x80 | ((c >> 6) & 0x3f)] + hexTable[0x80 | (c & 0x3f)];
  }
  if (lastPos === 0) return str;
  if (lastPos < len) return out + str.slice(lastPos);
  return out;
}

function qsEscape(str) {
  if (typeof str !== "string") {
    if (typeof str === "object") str = String(str);
    else str += "";
  }
  return encodeStr(str);
}

function hexValue(c) {
  if (c >= 48 && c <= 57) return c - 48;
  if (c >= 65 && c <= 70) return c - 55;
  if (c >= 97 && c <= 102) return c - 87;
  return -1;
}

function unescapeBuffer(s, decodeSpaces) {
  s = String(s);
  const out = Buffer.allocUnsafe(s.length);
  let index = 0;
  let outIndex = 0;
  while (index < s.length) {
    const c = s.charCodeAt(index);
    if (c === 43 && decodeSpaces) {
      out[outIndex++] = 32;
      index++;
      continue;
    }
    if (c === 37 && index + 2 < s.length) {
      const h = hexValue(s.charCodeAt(index + 1));
      const l = hexValue(s.charCodeAt(index + 2));
      if (h >= 0 && l >= 0) {
        out[outIndex++] = h * 16 + l;
        index += 3;
        continue;
      }
    }
    out[outIndex++] = c & 0xff;
    index++;
  }
  return out.slice(0, outIndex);
}

function qsUnescape(s, decodeSpaces) {
  try {
    return decodeURIComponent(s);
  } catch {
    return unescapeBuffer(s, decodeSpaces).toString();
  }
}

function stringifyPrimitive(v) {
  if (typeof v === "string") return v;
  if (typeof v === "number" && Number.isFinite(v)) return "" + v;
  if (typeof v === "bigint") return "" + v;
  if (typeof v === "boolean") return v ? "true" : "false";
  return "";
}

function stringify(obj, sep, eq, options) {
  sep = sep || "&";
  eq = eq || "=";
  let encode = qsEscape;
  if (options && typeof options.encodeURIComponent === "function") encode = options.encodeURIComponent;
  const convert = encode === qsEscape ? (v) => encodeStr(stringifyPrimitive(v)) : (v) => encode(stringifyPrimitive(v));
  if (obj !== null && typeof obj === "object") {
    const keys = Object.keys(obj);
    let fields = "";
    for (const k of keys) {
      const v = obj[k];
      const ks = convert(k) + eq;
      if (Array.isArray(v)) {
        if (v.length === 0) continue;
        if (fields) fields += sep;
        for (let j = 0; j < v.length; j++) {
          if (j) fields += sep;
          fields += ks + convert(v[j]);
        }
      } else {
        if (fields) fields += sep;
        fields += ks + convert(v);
      }
    }
    return fields;
  }
  return "";
}

function decodeStr(s, decoder) {
  try {
    return decoder(s);
  } catch {
    return qsUnescape(s, true);
  }
}

function parse(qs, sep, eq, options) {
  const obj = Object.create(null);
  if (typeof qs !== "string" || qs.length === 0) return obj;
  sep = sep ? String(sep) : "&";
  eq = eq ? String(eq) : "=";
  let maxKeys = 1000;
  if (options && typeof options.maxKeys === "number") maxKeys = options.maxKeys;
  const limit = maxKeys > 0 ? maxKeys : Infinity;
  let decode = qsUnescape;
  if (options && typeof options.decodeURIComponent === "function") decode = options.decodeURIComponent;
  let pairs = 0;
  for (const part of qs.split(sep)) {
    if (pairs >= limit) break;
    if (part.length === 0) continue;
    const idx = part.indexOf(eq);
    let key = idx >= 0 ? part.slice(0, idx) : part;
    let value = idx >= 0 ? part.slice(idx + eq.length) : "";
    const keyEncoded = /[%+]/.test(key);
    const valEncoded = /[%+]/.test(value);
    key = key.replace(/\+/g, "%20");
    value = value.replace(/\+/g, "%20");
    if (keyEncoded) key = decodeStr(key, decode);
    if (valEncoded) value = decodeStr(value, decode);
    pairs++;
    const cur = obj[key];
    if (cur === undefined) obj[key] = value;
    else if (Array.isArray(cur)) cur.push(value);
    else obj[key] = [cur, value];
  }
  return obj;
}

const querystring = {
  unescapeBuffer,
  unescape: qsUnescape,
  escape: qsEscape,
  stringify,
  encode: stringify,
  parse,
  decode: parse,
};

export { unescapeBuffer, qsUnescape as unescape, qsEscape as escape, stringify, stringify as encode, parse, parse as decode };
export default querystring;
`

func declareQuerystring(_ *driver.Paserati) {
	registerJSShim("querystring", querystringShim)
}
