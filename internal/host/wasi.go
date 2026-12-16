package host

// node:wasi - a WASI preview1 host written in JS over the fs module and
// the WebAssembly memory bridge. Import calls see a fresh `.buffer` (the
// bridge syncs memory around every host import), so each call builds its
// own DataView over the instance's exported memory.

const wasiShim = `import fs from "fs";
import tty from "tty";
import pathMod from "path";

const ESUCCESS = 0, EBADF = 8, EINVAL = 28, ENOSYS = 52, ENOTDIR = 54, ENOTSUP = 58, ENOTCAPABLE = 76, EISDIR = 31, ESPIPE = 70, EIO = 29;
const errnoByCode = {
  E2BIG: 1, EACCES: 2, EADDRINUSE: 3, EADDRNOTAVAIL: 4, EAFNOSUPPORT: 5, EAGAIN: 6, EALREADY: 7, EBADF: 8,
  EBUSY: 10, ECANCELED: 11, ECONNREFUSED: 14, ECONNRESET: 15, EEXIST: 20, EFAULT: 21, EFBIG: 22, EINTR: 27,
  EINVAL: 28, EIO: 29, EISDIR: 31, ELOOP: 32, EMFILE: 33, EMLINK: 34, ENAMETOOLONG: 37, ENFILE: 41,
  ENODEV: 43, ENOENT: 44, ENOMEM: 48, ENOSPC: 51, ENOSYS: 52, ENOTDIR: 54, ENOTEMPTY: 55, ENOTSUP: 58,
  ENOTTY: 59, ENXIO: 60, EPERM: 63, EPIPE: 64, EROFS: 69, ESPIPE: 70, ETIMEDOUT: 73, ETXTBSY: 74, EXDEV: 75,
};
const FT_UNKNOWN = 0, FT_CHAR = 2, FT_DIR = 3, FT_FILE = 4, FT_SOCKET = 6, FT_SYMLINK = 7, FT_BLOCK = 1;
const RIGHTS_ALL = (1n << 29n) - 1n;
const RIGHT_FD_READ = 1n << 1n, RIGHT_FD_SEEK = 1n << 2n, RIGHT_FD_TELL = 1n << 5n, RIGHT_FD_WRITE = 1n << 6n;
const TTY_RIGHTS = RIGHTS_ALL & ~(RIGHT_FD_SEEK | RIGHT_FD_TELL);
const FDFLAG_APPEND = 1;
const OFLAG_CREAT = 1, OFLAG_DIRECTORY = 2, OFLAG_EXCL = 4, OFLAG_TRUNC = 8;
const kExitCode = Symbol("kExitCode");
const encoder = new TextEncoder();
const decoder = new TextDecoder();
let warned = false;

function nodeError(Ctor, code, message) {
  const e = new Ctor(message);
  e.code = code;
  return e;
}
function describe(v) {
  if (v === null) return "Received null";
  if (v === undefined) return "Received undefined";
  if (typeof v === "function") return "Received function " + (v.name || "<anonymous>");
  if (typeof v === "object") {
    const name = v.constructor && v.constructor.name;
    return name ? "Received an instance of " + name : "Received " + String(v);
  }
  let shown = typeof v === "string" ? "'" + (v.length > 28 ? v.slice(0, 25) + "..." : v) + "'" : String(v);
  if (typeof v === "bigint") shown += "n";
  return "Received type " + typeof v + " (" + shown + ")";
}
function label(name) { return name.includes(".") ? "The \"" + name + "\" property" : "The \"" + name + "\" argument"; }
function invalidType(name, what, value) {
  return nodeError(TypeError, "ERR_INVALID_ARG_TYPE", label(name) + " must be " + what + ". " + describe(value));
}
function validateObject(v, name) {
  if (v === null || typeof v !== "object" || Array.isArray(v)) throw invalidType(name, "of type object", v);
}
function validateInt32(v, name) {
  if (typeof v !== "number") throw invalidType(name, "of type number", v);
  if (!Number.isInteger(v) || v < -2147483648 || v > 2147483647) {
    throw nodeError(RangeError, "ERR_OUT_OF_RANGE", "The value of \"" + name + "\" is out of range. It must be an integer >= -2147483648 && <= 2147483647. Received " + v);
  }
}

function errnoOf(e) {
  if (e && typeof e.code === "string" && errnoByCode[e.code] !== undefined) return errnoByCode[e.code];
  return EIO;
}
function filetypeOf(st) {
  if (st.isFile()) return FT_FILE;
  if (st.isDirectory()) return FT_DIR;
  if (st.isSymbolicLink()) return FT_SYMLINK;
  if (st.isCharacterDevice()) return FT_CHAR;
  if (st.isBlockDevice()) return FT_BLOCK;
  if (st.isSocket()) return FT_SOCKET;
  return FT_UNKNOWN;
}
function toNs(ms) { return BigInt(Math.trunc(ms * 1e6)); }
function num(v) { return typeof v === "bigint" ? Number(v) : v; }

class WASI {
  constructor(options = {}) {
    validateObject(options, "options");
    const { version } = options;
    if (typeof version !== "string") throw invalidType("options.version", "of type string", version);
    if (version !== "preview1" && version !== "unstable") {
      throw nodeError(TypeError, "ERR_INVALID_ARG_VALUE", "The property 'options.version' unsupported WASI version. Received '" + version + "'");
    }
    if (!warned) {
      warned = true;
      process.emitWarning("WASI is an experimental feature and might change at any time", "ExperimentalWarning");
    }
    const args = options.args === undefined ? [] : options.args;
    if (!Array.isArray(args)) throw invalidType("options.args", "an instance of Array", args);
    const env = [];
    if (options.env !== undefined) {
      validateObject(options.env, "options.env");
      for (const key of Object.keys(options.env)) {
        if (options.env[key] !== undefined) env.push(key + "=" + options.env[key]);
      }
    }
    const preopens = [];
    if (options.preopens !== undefined) {
      validateObject(options.preopens, "options.preopens");
      for (const key of Object.keys(options.preopens)) preopens.push([String(key), String(options.preopens[key])]);
    }
    const { stdin = 0, stdout = 1, stderr = 2, returnOnExit = true } = options;
    if (typeof returnOnExit !== "boolean") throw invalidType("options.returnOnExit", "of type boolean", returnOnExit);
    validateInt32(stdin, "options.stdin");
    validateInt32(stdout, "options.stdout");
    validateInt32(stderr, "options.stderr");

    const state = {
      memory: undefined,
      args: args.map(String),
      env,
      fds: new Map(),
      nextFd: 3,
      returnOnExit,
      exitCode: 0,
    };
    state.fds.set(0, { kind: "stdio", real: stdin });
    state.fds.set(1, { kind: "stdio", real: stdout });
    state.fds.set(2, { kind: "stdio", real: stderr });
    for (const [virt, real] of preopens) {
      state.fds.set(state.nextFd++, { kind: "dir", preopen: virt, host: pathMod.resolve(real), root: pathMod.resolve(real) });
    }
    this[kState] = state;
    this.wasiImport = makeImports(state);
    this.version = version;
    Object.defineProperty(this, "version", { enumerable: false });
    Object.defineProperty(this, kStartedKey, { value: false, writable: true, enumerable: false });
  }

  finalizeBindings(instance, { memory = instance?.exports?.memory } = {}) {
    if (this[kStartedKey]) throw nodeError(Error, "ERR_WASI_ALREADY_STARTED", "WASI instance has already started");
    validateObject(instance, "instance");
    validateObject(instance.exports, "instance.exports");
    if (!(memory instanceof WebAssembly.Memory)) {
      throw nodeError(TypeError, "ERR_INVALID_ARG_TYPE", "\"instance.exports.memory\" property must be a WebAssembly.Memory object");
    }
    this[kState].memory = memory;
    this[kStartedKey] = true;
  }

  start(instance) {
    this.finalizeBindings(instance);
    const { _start, _initialize } = instance.exports;
    if (typeof _start !== "function") throw invalidType("instance.exports._start", "of type function", _start);
    if (_initialize !== undefined) throw nodeError(TypeError, "ERR_INVALID_ARG_TYPE", label("instance.exports._initialize") + " must be undefined. " + describe(_initialize));
    try {
      _start();
    } catch (err) {
      if (err !== kExitCode) throw err;
    }
    return this[kState].exitCode;
  }

  initialize(instance) {
    this.finalizeBindings(instance);
    const { _start, _initialize } = instance.exports;
    if (_start !== undefined) throw nodeError(TypeError, "ERR_INVALID_ARG_TYPE", label("instance.exports._start") + " must be undefined. " + describe(_start));
    if (_initialize !== undefined) {
      if (typeof _initialize !== "function") throw invalidType("instance.exports._initialize", "of type function", _initialize);
      _initialize();
    }
  }

  getImportObject() {
    return { [this.version === "unstable" ? "wasi_unstable" : "wasi_snapshot_preview1"]: this.wasiImport };
  }
}
const kStartedKey = Symbol("kStarted");
const kState = Symbol("kState");

function makeImports(state) {
  const view = () => new DataView(state.memory.buffer);
  const bytes = () => new Uint8Array(state.memory.buffer);
  const readString = (ptr, len) => decoder.decode(bytes().subarray(ptr, ptr + len));
  const guard = (fn) => function (...a) {
    if (state.memory === undefined) return ENOSYS;
    try { return fn(...a); } catch (e) {
      if (e === kExitCode) throw e;
      return errnoOf(e);
    }
  };
  const entry = (fd) => state.fds.get(fd);
  const realFd = (e) => e.kind === "stdio" ? e.real : e.fd;

  function writeStrings(list, ptrsPtr, bufPtr) {
    const dv = view(), mem = bytes();
    for (const s of list) {
      dv.setUint32(ptrsPtr, bufPtr, true);
      ptrsPtr += 4;
      const b = encoder.encode(s);
      mem.set(b, bufPtr);
      mem[bufPtr + b.length] = 0;
      bufPtr += b.length + 1;
    }
    return ESUCCESS;
  }
  function sizes(list, countPtr, sizePtr) {
    const dv = view();
    dv.setUint32(countPtr, list.length, true);
    dv.setUint32(sizePtr, list.reduce((n, s) => n + encoder.encode(s).length + 1, 0), true);
    return ESUCCESS;
  }
  function iovecs(iovs, iovsLen) {
    const dv = view(), out = [];
    for (let i = 0; i < iovsLen; i++) {
      out.push([dv.getUint32(iovs + i * 8, true), dv.getUint32(iovs + i * 8 + 4, true)]);
    }
    return out;
  }
  function writeFilestat(ptr, st) {
    const dv = view();
    dv.setBigUint64(ptr, BigInt(st.dev), true);
    dv.setBigUint64(ptr + 8, BigInt(st.ino), true);
    dv.setUint8(ptr + 16, filetypeOf(st));
    dv.setBigUint64(ptr + 24, BigInt(st.nlink), true);
    dv.setBigUint64(ptr + 32, BigInt(st.size), true);
    dv.setBigUint64(ptr + 40, toNs(st.atimeMs), true);
    dv.setBigUint64(ptr + 48, toNs(st.mtimeMs), true);
    dv.setBigUint64(ptr + 56, toNs(st.ctimeMs), true);
  }
  // resolvePath maps a guest path relative to a directory fd onto the
  // host, refusing anything that escapes the preopened root.
  function resolvePath(dirfd, ptr, len) {
    const d = entry(dirfd);
    if (!d) return [EBADF];
    if (d.kind !== "dir") return [ENOTDIR];
    const p = readString(ptr, len);
    if (pathMod.isAbsolute(p)) return [ENOTCAPABLE];
    const host = pathMod.resolve(d.host, p);
    if (host !== d.root && !host.startsWith(d.root.endsWith(pathMod.sep) ? d.root : d.root + pathMod.sep)) return [ENOTCAPABLE];
    return [ESUCCESS, host, d];
  }
  function statFd(e) {
    if (e.kind === "dir") return fs.statSync(e.host);
    return fs.fstatSync(realFd(e));
  }

  const imports = {
    args_get: guard((argv, argvBuf) => writeStrings(state.args, argv, argvBuf)),
    args_sizes_get: guard((argc, argvBufSize) => sizes(state.args, argc, argvBufSize)),
    environ_get: guard((environ, environBuf) => writeStrings(state.env, environ, environBuf)),
    environ_sizes_get: guard((count, size) => sizes(state.env, count, size)),
    clock_res_get: guard((id, resPtr) => {
      if (id < 0 || id > 3) return EINVAL;
      view().setBigUint64(resPtr, id === 0 ? 1000n : 1n, true);
      return ESUCCESS;
    }),
    clock_time_get: guard((id, precision, timePtr) => {
      let t;
      if (id === 0) t = BigInt(Date.now()) * 1000000n;
      else if (id === 1) t = process.hrtime.bigint();
      else if (id === 2 || id === 3) {
        const u = process.cpuUsage();
        t = BigInt(u.user + u.system) * 1000n;
      } else return EINVAL;
      view().setBigUint64(timePtr, t, true);
      return ESUCCESS;
    }),
    fd_advise: guard((fd) => entry(fd) ? ESUCCESS : EBADF),
    fd_allocate: guard((fd, offset, len) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind !== "file") return EBADF;
      const want = num(offset) + num(len);
      if (fs.fstatSync(e.fd).size < want) fs.ftruncateSync(e.fd, want);
      return ESUCCESS;
    }),
    fd_close: guard((fd) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "file") fs.closeSync(e.fd);
      state.fds.delete(fd);
      return ESUCCESS;
    }),
    fd_datasync: guard((fd) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "file") fs.fdatasyncSync(e.fd);
      return ESUCCESS;
    }),
    fd_fdstat_get: guard((fd, ptr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      let type, rights = RIGHTS_ALL;
      if (e.kind === "dir") type = FT_DIR;
      else if (e.kind === "stdio" && tty.isatty(e.real)) { type = FT_CHAR; rights = TTY_RIGHTS; }
      else {
        try { type = filetypeOf(fs.fstatSync(realFd(e))); } catch { type = FT_UNKNOWN; }
        if (type === FT_CHAR) rights = RIGHTS_ALL;
      }
      const dv = view();
      dv.setUint8(ptr, type);
      dv.setUint16(ptr + 2, e.append ? FDFLAG_APPEND : 0, true);
      dv.setBigUint64(ptr + 8, rights, true);
      dv.setBigUint64(ptr + 16, rights, true);
      return ESUCCESS;
    }),
    fd_fdstat_set_flags: guard((fd, flags) => {
      const e = entry(fd);
      if (!e) return EBADF;
      e.append = (flags & FDFLAG_APPEND) !== 0;
      return ESUCCESS;
    }),
    fd_fdstat_set_rights: guard((fd) => entry(fd) ? ESUCCESS : EBADF),
    fd_filestat_get: guard((fd, ptr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      writeFilestat(ptr, statFd(e));
      return ESUCCESS;
    }),
    fd_filestat_set_size: guard((fd, size) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind !== "file") return EINVAL;
      fs.ftruncateSync(e.fd, num(size));
      return ESUCCESS;
    }),
    fd_filestat_set_times: guard((fd, atim, mtim, flags) => {
      const e = entry(fd);
      if (!e) return EBADF;
      const st = statFd(e);
      const [a, m] = pickTimes(st, atim, mtim, flags);
      if (e.kind === "dir") fs.utimesSync(e.host, a, m);
      else fs.futimesSync(realFd(e), a, m);
      return ESUCCESS;
    }),
    fd_pread: guard((fd, iovs, iovsLen, offset, nreadPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "dir") return EISDIR;
      let pos = num(offset), total = 0;
      for (const [buf, len] of iovecs(iovs, iovsLen)) {
        const n = fs.readSync(realFd(e), bytes(), buf, len, pos);
        total += n; pos += n;
        if (n < len) break;
      }
      view().setUint32(nreadPtr, total, true);
      return ESUCCESS;
    }),
    fd_prestat_get: guard((fd, ptr) => {
      const e = entry(fd);
      if (!e || e.preopen === undefined) return EBADF;
      const dv = view();
      dv.setUint8(ptr, 0);
      dv.setUint32(ptr + 4, encoder.encode(e.preopen).length, true);
      return ESUCCESS;
    }),
    fd_prestat_dir_name: guard((fd, pathPtr, pathLen) => {
      const e = entry(fd);
      if (!e || e.preopen === undefined) return EBADF;
      const b = encoder.encode(e.preopen);
      if (pathLen < b.length) return EINVAL;
      bytes().set(b, pathPtr);
      return ESUCCESS;
    }),
    fd_pwrite: guard((fd, iovs, iovsLen, offset, nwrittenPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "dir") return EISDIR;
      let pos = num(offset), total = 0;
      for (const [buf, len] of iovecs(iovs, iovsLen)) {
        const n = fs.writeSync(realFd(e), bytes(), buf, len, pos);
        total += n; pos += n;
      }
      view().setUint32(nwrittenPtr, total, true);
      return ESUCCESS;
    }),
    fd_read: guard((fd, iovs, iovsLen, nreadPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "dir") return EISDIR;
      let total = 0;
      for (const [buf, len] of iovecs(iovs, iovsLen)) {
        if (len === 0) continue;
        const pos = e.kind === "file" ? e.pos : null;
        let n;
        try {
          n = fs.readSync(realFd(e), bytes(), buf, len, pos);
        } catch (err) {
          if (err.code === "EAGAIN" && total === 0) { view().setUint32(nreadPtr, 0, true); return ESUCCESS; }
          if (err.code === "EOF") break;
          throw err;
        }
        if (e.kind === "file") e.pos += n;
        total += n;
        if (n < len) break;
      }
      view().setUint32(nreadPtr, total, true);
      return ESUCCESS;
    }),
    fd_readdir: guard((fd, buf, bufLen, cookie, bufusedPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind !== "dir") return ENOTDIR;
      const list = fs.readdirSync(e.host, { withFileTypes: true });
      const mem = bytes(), dv = view();
      let used = 0;
      for (let i = num(cookie); i < list.length && used < bufLen; i++) {
        const d = list[i];
        const name = encoder.encode(d.name);
        let ino = 0n;
        try { ino = BigInt(fs.lstatSync(pathMod.join(e.host, d.name)).ino); } catch {}
        const header = new Uint8Array(24);
        const hv = new DataView(header.buffer);
        hv.setBigUint64(0, BigInt(i + 1), true);
        hv.setBigUint64(8, ino, true);
        hv.setUint32(16, name.length, true);
        hv.setUint8(20, d.isDirectory() ? FT_DIR : d.isFile() ? FT_FILE : d.isSymbolicLink() ? FT_SYMLINK : d.isCharacterDevice() ? FT_CHAR : d.isBlockDevice() ? FT_BLOCK : d.isSocket() ? FT_SOCKET : FT_UNKNOWN);
        const rec = new Uint8Array(24 + name.length);
        rec.set(header, 0);
        rec.set(name, 24);
        const take = Math.min(rec.length, bufLen - used);
        mem.set(rec.subarray(0, take), buf + used);
        used += take;
      }
      dv.setUint32(bufusedPtr, used, true);
      return ESUCCESS;
    }),
    fd_renumber: guard((from, to) => {
      const a = entry(from), b = entry(to);
      if (!a || !b) return EBADF;
      if (b.kind === "file") fs.closeSync(b.fd);
      state.fds.set(to, a);
      state.fds.delete(from);
      return ESUCCESS;
    }),
    fd_seek: guard((fd, offset, whence, newOffsetPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind !== "file") return e.kind === "dir" ? EBADF : ESPIPE;
      const off = num(offset);
      let base;
      if (whence === 0) base = 0;
      else if (whence === 1) base = e.pos;
      else if (whence === 2) base = fs.fstatSync(e.fd).size;
      else return EINVAL;
      if (base + off < 0) return EINVAL;
      e.pos = base + off;
      view().setBigUint64(newOffsetPtr, BigInt(e.pos), true);
      return ESUCCESS;
    }),
    fd_sync: guard((fd) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "file") fs.fsyncSync(e.fd);
      return ESUCCESS;
    }),
    fd_tell: guard((fd, offsetPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind !== "file") return ESPIPE;
      view().setBigUint64(offsetPtr, BigInt(e.pos), true);
      return ESUCCESS;
    }),
    fd_write: guard((fd, iovs, iovsLen, nwrittenPtr) => {
      const e = entry(fd);
      if (!e) return EBADF;
      if (e.kind === "dir") return EISDIR;
      const mem = bytes();
      let total = 0;
      for (const [buf, len] of iovecs(iovs, iovsLen)) {
        if (len === 0) continue;
        let pos = null;
        if (e.kind === "file") pos = e.append ? fs.fstatSync(e.fd).size : e.pos;
        const n = fs.writeSync(realFd(e), mem, buf, len, pos);
        if (e.kind === "file") e.pos = pos + n;
        total += n;
      }
      view().setUint32(nwrittenPtr, total, true);
      return ESUCCESS;
    }),
    path_create_directory: guard((fd, ptr, len) => {
      const [err, host] = resolvePath(fd, ptr, len);
      if (err) return err;
      fs.mkdirSync(host);
      return ESUCCESS;
    }),
    path_filestat_get: guard((fd, flags, ptr, len, statPtr) => {
      const [err, host] = resolvePath(fd, ptr, len);
      if (err) return err;
      writeFilestat(statPtr, (flags & 1) ? fs.statSync(host) : fs.lstatSync(host));
      return ESUCCESS;
    }),
    path_filestat_set_times: guard((fd, flags, ptr, len, atim, mtim, fstFlags) => {
      const [err, host] = resolvePath(fd, ptr, len);
      if (err) return err;
      const st = fs.statSync(host);
      const [a, m] = pickTimes(st, atim, mtim, fstFlags);
      fs.utimesSync(host, a, m);
      return ESUCCESS;
    }),
    path_link: guard((oldFd, oldFlags, oldPtr, oldLen, newFd, newPtr, newLen) => {
      const [e1, from] = resolvePath(oldFd, oldPtr, oldLen);
      if (e1) return e1;
      const [e2, to] = resolvePath(newFd, newPtr, newLen);
      if (e2) return e2;
      fs.linkSync(from, to);
      return ESUCCESS;
    }),
    path_open: guard((dirfd, dirflags, ptr, len, oflags, rightsBase, rightsInheriting, fdflags, fdPtr) => {
      const [err, host] = resolvePath(dirfd, ptr, len);
      if (err) return err;
      let st;
      try { st = fs.statSync(host); } catch (e) { if (!(oflags & OFLAG_CREAT)) throw e; }
      if (oflags & OFLAG_DIRECTORY) {
        if (!st) return errnoByCode.ENOENT;
        if (!st.isDirectory()) return ENOTDIR;
      }
      let rec;
      if (st && st.isDirectory()) {
        if (oflags & (OFLAG_CREAT | OFLAG_EXCL)) return errnoByCode.EEXIST;
        rec = { kind: "dir", host, root: entry(dirfd).root };
      } else {
        const rb = BigInt(rightsBase);
        const canRead = (rb & RIGHT_FD_READ) !== 0n, canWrite = (rb & RIGHT_FD_WRITE) !== 0n;
        const C = fs.constants;
        let flags = canWrite ? (canRead ? C.O_RDWR : C.O_WRONLY) : C.O_RDONLY;
        if (oflags & OFLAG_CREAT) flags |= C.O_CREAT;
        if (oflags & OFLAG_EXCL) flags |= C.O_EXCL;
        if (oflags & OFLAG_TRUNC) flags |= C.O_TRUNC;
        const fd = fs.openSync(host, flags, 0o666);
        rec = { kind: "file", fd, pos: 0, append: (fdflags & FDFLAG_APPEND) !== 0 };
      }
      const n = state.nextFd++;
      state.fds.set(n, rec);
      view().setUint32(fdPtr, n, true);
      return ESUCCESS;
    }),
    path_readlink: guard((fd, ptr, len, buf, bufLen, bufusedPtr) => {
      const [err, host] = resolvePath(fd, ptr, len);
      if (err) return err;
      const target = encoder.encode(fs.readlinkSync(host));
      const n = Math.min(target.length, bufLen);
      bytes().set(target.subarray(0, n), buf);
      view().setUint32(bufusedPtr, n, true);
      return ESUCCESS;
    }),
    path_remove_directory: guard((fd, ptr, len) => {
      const [err, host] = resolvePath(fd, ptr, len);
      if (err) return err;
      fs.rmdirSync(host);
      return ESUCCESS;
    }),
    path_rename: guard((oldFd, oldPtr, oldLen, newFd, newPtr, newLen) => {
      const [e1, from] = resolvePath(oldFd, oldPtr, oldLen);
      if (e1) return e1;
      const [e2, to] = resolvePath(newFd, newPtr, newLen);
      if (e2) return e2;
      fs.renameSync(from, to);
      return ESUCCESS;
    }),
    path_symlink: guard((oldPtr, oldLen, fd, newPtr, newLen) => {
      const target = readString(oldPtr, oldLen);
      const [err, host] = resolvePath(fd, newPtr, newLen);
      if (err) return err;
      fs.symlinkSync(target, host);
      return ESUCCESS;
    }),
    path_unlink_file: guard((fd, ptr, len) => {
      const [err, host] = resolvePath(fd, ptr, len);
      if (err) return err;
      fs.unlinkSync(host);
      return ESUCCESS;
    }),
    poll_oneoff: guard((inPtr, outPtr, nsubs, neventsPtr) => {
      if (nsubs === 0) return EINVAL;
      const dv = view();
      let sleepNs = null, events = 0;
      const ready = [];
      for (let i = 0; i < nsubs; i++) {
        const s = inPtr + i * 48;
        const userdata = dv.getBigUint64(s, true);
        const type = dv.getUint8(s + 8);
        if (type === 0) {
          const timeout = dv.getBigUint64(s + 24, true);
          const absolute = (dv.getUint16(s + 40, true) & 1) !== 0;
          let ns = timeout;
          if (absolute) {
            const clock = dv.getUint32(s + 16, true);
            const now = clock === 0 ? BigInt(Date.now()) * 1000000n : process.hrtime.bigint();
            ns = timeout > now ? timeout - now : 0n;
          }
          if (sleepNs === null || ns < sleepNs) sleepNs = ns;
          ready.push([userdata, 0, 0]);
        } else {
          ready.push([userdata, type, -1]);
        }
      }
      const fdEvents = ready.filter((r) => r[2] === -1);
      const out = fdEvents.length > 0 ? fdEvents : ready.filter((r) => r[1] === 0).slice(0, 1);
      if (fdEvents.length === 0 && sleepNs !== null && sleepNs > 0n) {
        const ms = Number(sleepNs / 1000000n);
        if (ms > 0) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
      }
      for (const [userdata, type] of out) {
        const o = outPtr + events * 32;
        dv.setBigUint64(o, userdata, true);
        dv.setUint16(o + 8, 0, true);
        dv.setUint8(o + 10, type);
        if (type !== 0) dv.setBigUint64(o + 16, 0n, true);
        events++;
      }
      view().setUint32(neventsPtr, events, true);
      return ESUCCESS;
    }),
    proc_exit: function (rval) {
      if (!state.returnOnExit) process.exit(rval);
      state.exitCode = rval;
      throw kExitCode;
    },
    proc_raise: guard(() => ENOSYS),
    random_get: guard((buf, len) => {
      const mem = bytes();
      for (let off = 0; off < len; off += 65536) {
        crypto.getRandomValues(mem.subarray(buf + off, buf + Math.min(len, off + 65536)));
      }
      return ESUCCESS;
    }),
    sched_yield: guard(() => ESUCCESS),
    sock_accept: guard(() => ENOTSUP),
    sock_recv: guard(() => ENOTSUP),
    sock_send: guard(() => ENOTSUP),
    sock_shutdown: guard(() => ENOTSUP),
  };
  for (const [name, n] of Object.entries(arity)) Object.defineProperty(imports[name], "length", { value: n });
  return imports;
}
const arity = {"args_get":2,"args_sizes_get":2,"clock_res_get":2,"clock_time_get":3,"environ_get":2,"environ_sizes_get":2,"fd_advise":4,"fd_allocate":3,"fd_close":1,"fd_datasync":1,"fd_fdstat_get":2,"fd_fdstat_set_flags":2,"fd_fdstat_set_rights":3,"fd_filestat_get":2,"fd_filestat_set_size":2,"fd_filestat_set_times":4,"fd_pread":5,"fd_prestat_get":2,"fd_prestat_dir_name":3,"fd_pwrite":5,"fd_read":4,"fd_readdir":5,"fd_renumber":2,"fd_seek":4,"fd_sync":1,"fd_tell":2,"fd_write":4,"path_create_directory":3,"path_filestat_get":5,"path_filestat_set_times":7,"path_link":7,"path_open":9,"path_readlink":6,"path_remove_directory":3,"path_rename":6,"path_symlink":5,"path_unlink_file":3,"poll_oneoff":4,"proc_exit":1,"proc_raise":1,"random_get":2,"sched_yield":0,"sock_accept":3,"sock_recv":6,"sock_send":5,"sock_shutdown":2};

function pickTimes(st, atim, mtim, flags) {
  const now = Date.now() / 1000;
  let a = st.atimeMs / 1000, m = st.mtimeMs / 1000;
  if (flags & 1) a = Number(BigInt(atim) / 1000n) / 1e6;
  if (flags & 2) a = now;
  if (flags & 4) m = Number(BigInt(mtim) / 1000n) / 1e6;
  if (flags & 8) m = now;
  return [a, m];
}

export { WASI };
export default { WASI };
`

func declareWASI() {
	registerJSShim("wasi", wasiShim)
	registerBuiltinName("wasi")
}
