package host

// testRunnerShim is node:test: test/it, describe/suite, hooks, skip/todo/
// only, t.test subtests, t.diagnostic/plan/assert/mock, and mock.fn/
// method/getter/setter/timers. Tests run in order once the file has
// loaded; results go to the spec reporter (Node's default) on stdout, the
// summary is printed when the event loop empties, and a failure sets
// process.exitCode = 1. node:test/reporters exposes spec/tap/dot/junit/
// lcov as async-generator reporters over the same event stream.
const testRunnerShim = `import assertModule from "assert";
import { inspect } from "util";

const kPass = "✔", kFail = "✖", kSkip = "﹣", kInfo = "ℹ", kSuite = "▶";
const useColor = !!(process.stdout && process.stdout.isTTY) && !process.env.NO_COLOR;
const color = (code, s) => useColor ? "\x1b[" + code + "m" + s + "\x1b[39m" : s;
const now = () => (typeof performance !== "undefined" ? performance.now() : Date.now());
const write = (s) => process.stdout.write(s);

function formatError(err, indent) {
  let text;
  if (err !== null && typeof err === "object" && "message" in err) {
    const head = (err.name || "Error") + (err.code ? " [" + err.code + "]" : "") + ": " + err.message;
    const stack = String(err.stack || "");
    text = stack.startsWith((err.name || "Error")) ? stack : head + (stack ? "\n" + stack : "");
    const props = Object.assign({}, err);
    if (Object.keys(props).length > 0) {
      try {
        const shown = inspect(props);
        if (shown !== "[object Object]") text += " " + shown;
      } catch {}
    }
  } else {
    try { text = inspect(err); } catch { text = String(err); }
  }
  return text.split("\n").map((l) => indent + l).join("\n");
}

function callSite() {
  const stack = String(new Error().stack || "").split("\n");
  for (const line of stack) {
    const m = line.match(/\(?((?:file:\/\/)?\/[^():]+):(\d+):(\d+)\)?\s*$/);
    if (m && !m[1].includes("noderati-shim")) return m[1] + ":" + m[2] + ":" + m[3];
  }
  return undefined;
}

// --- reporting ---------------------------------------------------------
const listeners = [];
function emitEvent(type, data) {
  for (const l of listeners) l({ type, data });
}

const counts = { tests: 0, suites: 0, pass: 0, fail: 0, cancelled: 0, skipped: 0, todo: 0 };
const failures = [];
const startTime = now();

function specLine(test, symbolColor) {
  const indent = "  ".repeat(test.nesting);
  let symbol = kPass, c = 32;
  if (test.skipped) { symbol = kSkip; c = 90; }
  else if (!test.passed) { symbol = kFail; c = 31; }
  let line = indent + color(c, symbol + " " + test.name) + " " + color(90, "(" + test.duration + "ms)");
  if (test.skipped) line += " # " + (typeof test.skipped === "string" ? test.skipped : "SKIP");
  else if (test.todoMsg !== undefined) line += " # " + (typeof test.todoMsg === "string" ? test.todoMsg : "TODO");
  return line;
}

const specReporter = {
  start(test) {
    if (test.isSuite || test.hasChildren) write("  ".repeat(test.nesting) + kSuite + " " + test.name + "\n");
  },
  end(test) {
    let out = specLine(test) + "\n";
    for (const d of test.diagnostics) out += "  ".repeat(test.nesting) + color(34, kInfo + " " + d) + "\n";
    write(out);
  },
};

let reporterOverride = null;

function reportStart(test) {
  emitEvent("test:start", test.eventData());
  if (!reporterOverride) specReporter.start(test);
}

function reportEnd(test) {
  if (test.isSuite) counts.suites++;
  else {
    counts.tests++;
    if (test.skipped) counts.skipped++;
    else if (test.todoMsg !== undefined) counts.todo++;
    else if (test.passed) counts.pass++;
    else counts.fail++;
  }
  if (!test.passed && !test.skipped && test.todoMsg === undefined && !test.failedChildren) failures.push(test);
  emitEvent(test.passed ? "test:pass" : "test:fail", test.eventData());
  if (!reporterOverride) specReporter.end(test);
}

let summaryPrinted = false;
function printSummary() {
  if (summaryPrinted) return;
  summaryPrinted = true;
  const duration = Number((now() - startTime).toFixed(6));
  emitEvent("test:summary", { counts: Object.assign({}, counts), duration_ms: duration, success: counts.fail === 0 });
  if (!reporterOverride) {
    let out = "";
    for (const k of ["tests", "suites", "pass", "fail", "cancelled", "skipped", "todo"]) {
      out += color(34, kInfo + " " + k + " " + counts[k]) + "\n";
    }
    out += color(34, kInfo + " duration_ms " + duration) + "\n";
    if (failures.length > 0) {
      out += "\n" + color(31, kFail + " failing tests:") + "\n";
      for (const t of failures) {
        out += "\n";
        if (t.loc) out += "test at " + t.loc.replace(process.cwd() + "/", "") + "\n";
        out += specLine(Object.assign(Object.create(Object.getPrototypeOf(t)), t, { nesting: 0 })) + "\n";
        if (t.error !== undefined) out += formatError(t.error, "  ") + "\n";
      }
    }
    write(out);
  }
  if (counts.fail > 0) process.exitCode = 1;
}

// --- tests -------------------------------------------------------------
function normalizeArgs(name, options, fn) {
  if (typeof name === "function") { fn = name; options = {}; name = fn.name || "<anonymous>"; }
  else if (typeof name === "object" && name !== null) { fn = options; options = name; name = (fn && fn.name) || "<anonymous>"; }
  else if (typeof options === "function") { fn = options; options = {}; }
  if (options == null) options = {};
  if (typeof fn !== "function") fn = undefined;
  return { name: String(name === undefined ? "<anonymous>" : name), options, fn };
}

class Test {
  constructor(name, options, fn, parent, isSuite) {
    this.name = name;
    this.options = options;
    this.fn = fn;
    this.parent = parent;
    this.isSuite = isSuite;
    this.nesting = parent && parent !== root ? parent.nesting + 1 : 0;
    this.children = [];
    this.hooks = { before: [], after: [], beforeEach: [], afterEach: [] };
    this.diagnostics = [];
    this.passed = true;
    this.error = undefined;
    this.skipped = options.skip ? options.skip : false;
    this.todoMsg = options.todo ? options.todo : undefined;
    this.duration = 0;
    this.hasChildren = false;
    this.failedChildren = false;
    this.loc = callSite();
    this.mock = undefined;
    this.planned = undefined;
    this.assertions = 0;
    this.abort = typeof AbortController === "function" ? new AbortController() : null;
  }
  get fullName() {
    return this.parent && this.parent !== root ? this.parent.fullName + " > " + this.name : this.name;
  }
  eventData() {
    return {
      name: this.name, nesting: this.nesting, file: this.loc ? this.loc.split(":")[0] : undefined,
      skip: this.skipped || undefined, todo: this.todoMsg,
      details: { duration_ms: this.duration, error: this.error, type: this.isSuite ? "suite" : "test" },
    };
  }
  allBeforeEach() {
    const chain = [];
    for (let s = this.parent; s; s = s.parent) chain.unshift(...s.hooks.beforeEach);
    return chain;
  }
  allAfterEach() {
    const chain = [];
    for (let s = this.parent; s; s = s.parent) chain.push(...s.hooks.afterEach);
    return chain;
  }
  async runHooks(list, ctx) {
    for (const h of list) await callWithDone(h.fn, ctx);
  }
  async run() {
    const start = now();
    if (this.skipped) {
      this.duration = Number((now() - start).toFixed(6));
      reportEnd(this);
      return;
    }
    const ctx = this.isSuite ? new SuiteContext(this) : new TestContext(this);
    try {
      if (!this.isSuite) await this.runHooks(this.allBeforeEach(), ctx);
      if (this.isSuite) {
        if (this.children.length) this.hasChildren = true;
        reportStart(this);
        await this.runHooks(this.hooks.before, ctx);
        for (const child of this.children) await child.run();
        await this.runHooks(this.hooks.after, ctx);
      } else if (this.fn) {
        await callWithDone(this.fn, ctx);
        await this.drainChildren();
        await this.runHooks(this.hooks.after, ctx);
      }
      if (!this.isSuite) await this.runHooks(this.allAfterEach(), ctx);
      if (this.planned !== undefined && this.planned !== this.assertions + this.children.length) {
        throw new Error("plan expected " + this.planned + " assertions but received " + (this.assertions + this.children.length));
      }
    } catch (err) {
      if (err && err.__noderatiSkip) {
        this.skipped = err.message || true;
      } else {
        this.passed = false;
        this.error = err;
      }
    }
    if (this.mock) this.mock.restoreAll();
    if (this.children.some((c) => !c.passed && c.todoMsg === undefined)) {
      if (this.passed) {
        this.passed = false;
        this.failedChildren = true;
        this.error = new Error((this.children.filter((c) => !c.passed).length) + " subtest" +
          (this.children.filter((c) => !c.passed).length === 1 ? "" : "s") + " failed");
      }
    }
    if (this.runtimeSkip !== undefined) this.skipped = this.runtimeSkip || true;
    if (this.runtimeTodo !== undefined) this.todoMsg = this.runtimeTodo || true;
    this.duration = Number((now() - start).toFixed(6));
    reportEnd(this);
  }
  async drainChildren() {
    for (let i = 0; i < this.children.length; i++) {
      const child = this.children[i];
      if (!child.promise) child.promise = this.startChild(child);
      await child.promise;
    }
  }
  startChild(child) {
    if (!this.hasChildren) {
      this.hasChildren = true;
      if (!this.isSuite) reportStart(this);
    }
    return child.run();
  }
}

function callWithDone(fn, ctx) {
  if (fn.length >= 2) {
    return new Promise((resolve, reject) => {
      try {
        const r = fn.call(ctx, ctx, (err) => (err ? reject(err) : resolve()));
        if (r && typeof r.then === "function") {
          reject(new Error("passed a callback but also returned a Promise"));
        }
      } catch (e) { reject(e); }
    });
  }
  return Promise.resolve().then(() => fn.call(ctx, ctx));
}

class SkipSignal extends Error {}

class TestContext {
  #test;
  constructor(test) { this.#test = test; }
  get name() { return this.#test.name; }
  get fullName() { return this.#test.fullName; }
  get filePath() { return this.#test.loc ? this.#test.loc.split(":")[0] : undefined; }
  get signal() { return this.#test.abort ? this.#test.abort.signal : undefined; }
  get error() { return this.#test.error; }
  get passed() { return this.#test.passed; }
  get attempt() { return 0; }
  get workerId() { return undefined; }
  get tags() { return []; }
  get mock() {
    if (!this.#test.mock) this.#test.mock = new MockTracker();
    return this.#test.mock;
  }
  get assert() {
    const test = this.#test;
    const out = {};
    for (const key of Object.keys(assertModule)) {
      if (typeof assertModule[key] === "function" && key !== "AssertionError" && key !== "Assert" && key !== "strict" && key !== "CallTracker") {
        out[key] = function (...args) { test.assertions++; return assertModule[key](...args); };
      }
    }
    out.ok = function (...args) { test.assertions++; return assertModule.ok(...args); };
    out.snapshot = function () {
      const err = new Error("t.assert.snapshot is not implemented in noderati");
      err.code = "ERR_NODERATI_NOT_IMPLEMENTED";
      throw err;
    };
    out.fileSnapshot = out.snapshot;
    return out;
  }
  diagnostic(message) { this.#test.diagnostics.push(String(message)); }
  plan(count) { this.#test.planned = count; }
  runOnly(value) {}
  skip(message) { this.#test.runtimeSkip = message === undefined ? true : String(message); }
  todo(message) { this.#test.runtimeTodo = message === undefined ? true : String(message); }
  test(name, options, fn) {
    const a = normalizeArgs(name, options, fn);
    const parent = this.#test;
    const child = new Test(a.name, a.options, a.fn, parent, false);
    parent.children.push(child);
    child.promise = parent.startChild(child);
    return child.promise.then(() => undefined);
  }
  before(fn) { this.#test.hooks.before.push({ fn }); }
  after(fn) { this.#test.hooks.after.push({ fn }); }
  beforeEach(fn) { this.#test.hooks.beforeEach.push({ fn }); }
  afterEach(fn) { this.#test.hooks.afterEach.push({ fn }); }
  async waitFor(condition, { interval = 50, timeout = 1000 } = {}) {
    const deadline = Date.now() + timeout;
    let lastError;
    while (Date.now() <= deadline) {
      try { return await condition(); } catch (e) { lastError = e; }
      await new Promise((r) => setTimeout(r, interval));
    }
    throw lastError || new Error("waitFor timed out");
  }
}

class SuiteContext {
  #suite;
  constructor(suite) { this.#suite = suite; }
  get name() { return this.#suite.name; }
  get fullName() { return this.#suite.fullName; }
  get signal() { return this.#suite.abort ? this.#suite.abort.signal : undefined; }
  get filePath() { return this.#suite.loc ? this.#suite.loc.split(":")[0] : undefined; }
}

// The root: top-level tests and suites, run one after another.
const root = new Test("<root>", {}, undefined, null, true);
root.nesting = -1;
let currentSuite = root;
let queueRunning = null;

function scheduleRoot() {
  if (queueRunning) return queueRunning;
  queueRunning = new Promise((resolve) => setImmediate(resolve)).then(async () => {
    for (let i = 0; i < root.children.length; i++) {
      const child = root.children[i];
      if (!child.promise) child.promise = child.run();
      await child.promise;
    }
    queueRunning = null;
  });
  return queueRunning;
}

process.on("beforeExit", () => {
  if (root.children.length > 0 && !queueRunning) printSummary();
});

function addTest(name, options, fn, overrides) {
  const a = normalizeArgs(name, options, fn);
  Object.assign(a.options, overrides);
  const parent = currentSuite;
  const t = new Test(a.name, a.options, a.fn, parent, false);
  parent.children.push(t);
  if (parent === root) {
    scheduleRoot();
    return new Promise((resolve) => {
      const check = () => (t.promise ? t.promise.then(() => resolve()) : setImmediate(check));
      check();
    });
  }
  return Promise.resolve();
}

function addSuite(name, options, fn, overrides) {
  const a = normalizeArgs(name, options, fn);
  Object.assign(a.options, overrides);
  const parent = currentSuite;
  const s = new Test(a.name, a.options, a.fn, parent, true);
  parent.children.push(s);
  if (a.fn) {
    const prev = currentSuite;
    currentSuite = s;
    try {
      const r = a.fn.call(new SuiteContext(s), new SuiteContext(s));
      if (r && typeof r.then === "function") r.then(undefined, (err) => { s.passed = false; s.error = err; });
    } catch (err) {
      s.passed = false;
      s.error = err;
    } finally {
      currentSuite = prev;
    }
  }
  if (parent === root) scheduleRoot();
  return Promise.resolve();
}

function makeVariants(base, overridesKey) {
  const f = function (name, options, fn) { return base(name, options, fn, {}); };
  f.skip = (name, options, fn) => base(name, options, fn, { skip: true });
  f.todo = (name, options, fn) => base(name, options, fn, { todo: true });
  f.only = (name, options, fn) => base(name, options, fn, { only: true });
  f.expectFailure = (name, options, fn) => base(name, options, fn, {});
  return f;
}

export const test = makeVariants(addTest);
export const it = test;
export const describe = makeVariants(addSuite);
export const suite = describe;
Object.defineProperty(test, "name", { value: "test" });

function hookAdder(kind) {
  return function (fn, options) {
    const target = currentSuite;
    target.hooks[kind].push({ fn, options });
  };
}
export const before = hookAdder("before");
export const after = hookAdder("after");
export const beforeEach = hookAdder("beforeEach");
export const afterEach = hookAdder("afterEach");
export const skip = test.skip;
export const todo = test.todo;
export const only = test.only;
export const expectFailure = test.expectFailure;

export function run() {
  const err = new Error("node:test run() is not implemented in noderati");
  err.code = "ERR_NODERATI_NOT_IMPLEMENTED";
  throw err;
}
export function getTestContext() { return undefined; }
export const snapshot = {
  setDefaultSnapshotSerializers() {},
  setResolveSnapshotPath() {},
};
export const assert = {
  register(name, fn) { assertModule[name] = fn; },
};

// --- mocking -----------------------------------------------------------
class MockFunctionContext {
  #calls = [];
  #impl;
  #original;
  #onceImpls = new Map();
  #restore;
  #times;
  constructor(impl, original, restore, times) {
    this.#impl = impl;
    this.#original = original;
    this.#restore = restore;
    this.#times = times;
  }
  get calls() { return this.#calls.slice(); }
  callCount() { return this.#calls.length; }
  mockImplementation(fn) { this.#impl = fn; }
  mockImplementationOnce(fn, onCall) { this.#onceImpls.set(onCall === undefined ? this.#calls.length : onCall, fn); }
  resetCalls() { this.#calls.length = 0; }
  restore() { if (this.#restore) this.#restore(); }
  _record(call) { this.#calls.push(call); }
  _pick() {
    const n = this.#calls.length;
    if (this.#onceImpls.has(n)) { const fn = this.#onceImpls.get(n); this.#onceImpls.delete(n); return fn; }
    if (this.#times !== undefined && n >= this.#times) return this.#original;
    return this.#impl;
  }
}

function makeMock(original, implementation, options, restore) {
  const ctx = new MockFunctionContext(implementation, original, restore, options && options.times);
  const mockFn = function (...args) {
    const impl = ctx._pick();
    const call = { arguments: args, error: undefined, result: undefined, stack: new Error(), target: new.target, this: this };
    try {
      call.result = new.target ? Reflect.construct(impl, args, new.target) : (impl ? impl.apply(this, args) : undefined);
      return call.result;
    } catch (e) {
      call.error = e;
      throw e;
    } finally {
      ctx._record(call);
    }
  };
  Object.defineProperty(mockFn, "mock", { value: ctx, enumerable: false });
  if (original) {
    try { Object.defineProperty(mockFn, "name", { value: original.name }); } catch {}
    try { Object.defineProperty(mockFn, "length", { value: original.length }); } catch {}
  }
  return mockFn;
}

class MockTimers {
  #enabled = false;
  #now = 0;
  #timers = [];
  #id = 0;
  #saved = null;
  #apis = [];
  enable(options = {}) {
    if (this.#enabled) throw Object.assign(new Error("MockTimers is already enabled!"), { code: "ERR_INVALID_STATE" });
    this.#enabled = true;
    this.#apis = options.apis || ["setInterval", "setTimeout", "setImmediate", "Date"];
    this.#now = options.now instanceof Date ? options.now.getTime() : (options.now || 0);
    this.#saved = { setTimeout, clearTimeout, setInterval, clearInterval, setImmediate, clearImmediate, Date };
    const self = this;
    const add = (fn, delay, args, repeat) => {
      const id = ++self.#id;
      self.#timers.push({ id, fn, at: self.#now + Math.max(1, delay | 0), args, repeat: repeat ? Math.max(1, delay | 0) : 0 });
      return { id, ref() { return this; }, unref() { return this; }, hasRef() { return true; }, refresh() { return this; }, [Symbol.toPrimitive]() { return id; } };
    };
    const clear = (t) => {
      const id = t && typeof t === "object" ? t.id : t;
      self.#timers = self.#timers.filter((x) => x.id !== id);
    };
    if (this.#apis.includes("setTimeout")) {
      globalThis.setTimeout = (fn, delay, ...args) => add(fn, delay, args, false);
      globalThis.clearTimeout = clear;
    }
    if (this.#apis.includes("setInterval")) {
      globalThis.setInterval = (fn, delay, ...args) => add(fn, delay, args, true);
      globalThis.clearInterval = clear;
    }
    if (this.#apis.includes("setImmediate")) {
      globalThis.setImmediate = (fn, ...args) => { const t = add(fn, 0, args, false); return t; };
      globalThis.clearImmediate = clear;
    }
    if (this.#apis.includes("Date")) {
      const RealDate = this.#saved.Date;
      const MockDate = function (...args) {
        if (!new.target) return new RealDate(self.#now).toString();
        return args.length ? new RealDate(...args) : new RealDate(self.#now);
      };
      MockDate.now = () => self.#now;
      MockDate.parse = RealDate.parse;
      MockDate.UTC = RealDate.UTC;
      MockDate.prototype = RealDate.prototype;
      globalThis.Date = MockDate;
    }
  }
  tick(ms = 1) {
    const target = this.#now + ms;
    for (;;) {
      this.#timers.sort((a, b) => a.at - b.at || a.id - b.id);
      const next = this.#timers[0];
      if (!next || next.at > target) break;
      this.#now = next.at;
      if (next.repeat) next.at += next.repeat;
      else this.#timers.shift();
      next.fn(...next.args);
    }
    this.#now = target;
  }
  runAll() {
    let guard = 0;
    while (this.#timers.length && guard++ < 100000) {
      this.#timers.sort((a, b) => a.at - b.at || a.id - b.id);
      this.tick(this.#timers[0].at - this.#now);
    }
  }
  setTime(ms) { this.#now = ms; }
  reset() {
    if (!this.#enabled) return;
    Object.assign(globalThis, this.#saved);
    this.#enabled = false;
    this.#timers = [];
  }
  [Symbol.dispose]() { this.reset(); }
}

export class MockTracker {
  #mocks = [];
  #timers;
  get timers() {
    if (!this.#timers) this.#timers = new MockTimers();
    return this.#timers;
  }
  fn(original, implementation, options) {
    if (original !== null && typeof original === "object") { options = original; original = undefined; implementation = undefined; }
    else if (implementation !== null && typeof implementation === "object") { options = implementation; implementation = original; }
    if (original === undefined) original = function () {};
    if (implementation === undefined) implementation = original;
    const m = makeMock(original, implementation, options, undefined);
    this.#mocks.push(m.mock);
    return m;
  }
  method(object, methodName, implementation, options) {
    if (implementation !== null && typeof implementation === "object" && typeof implementation !== "function") {
      options = implementation;
      implementation = undefined;
    }
    options = options || {};
    let descriptor;
    for (let o = object; o && !descriptor; o = Object.getPrototypeOf(o)) {
      descriptor = Object.getOwnPropertyDescriptor(o, methodName);
    }
    const ownDescriptor = Object.getOwnPropertyDescriptor(object, methodName);
    const key = options.getter ? "get" : options.setter ? "set" : "value";
    const original = descriptor ? descriptor[key] : undefined;
    if (typeof original !== "function") {
      const err = new TypeError('The "methodName" argument must be a method. Received ' + typeof original);
      err.code = "ERR_INVALID_ARG_VALUE";
      throw err;
    }
    const restore = () => {
      if (ownDescriptor) Object.defineProperty(object, methodName, ownDescriptor);
      else delete object[methodName];
    };
    const m = makeMock(original, implementation === undefined ? original : implementation, options, restore);
    const newDescriptor = Object.assign({}, descriptor || { configurable: true, enumerable: false, writable: true });
    newDescriptor[key] = m;
    Object.defineProperty(object, methodName, newDescriptor);
    this.#mocks.push(m.mock);
    return m;
  }
  getter(object, methodName, implementation, options) {
    return this.method(object, methodName, implementation, Object.assign({}, options, { getter: true }));
  }
  setter(object, methodName, implementation, options) {
    return this.method(object, methodName, implementation, Object.assign({}, options, { setter: true }));
  }
  property(object, propertyName, value) {
    const descriptor = Object.getOwnPropertyDescriptor(object, propertyName);
    const original = object[propertyName];
    let current = arguments.length > 2 ? value : original;
    let accesses = [];
    const mockCtx = {
      get accesses() { return accesses.slice(); },
      get accessCount() { return accesses.length; },
      mockImplementation(v) { current = v; },
      mockImplementationOnce(v) { const prev = current; current = v; this._once = prev; },
      resetAccesses() { accesses = []; },
      restore() { if (descriptor) Object.defineProperty(object, propertyName, descriptor); else delete object[propertyName]; },
    };
    Object.defineProperty(object, propertyName, {
      configurable: true,
      enumerable: descriptor ? descriptor.enumerable : true,
      get() { accesses.push({ type: "get", value: current }); return current; },
      set(v) { accesses.push({ type: "set", value: v }); current = v; },
    });
    this.#mocks.push(mockCtx);
    return Object.assign(object, {}) && { mock: mockCtx };
  }
  reset() {
    this.restoreAll();
    if (this.#timers) this.#timers.reset();
    this.#mocks = [];
  }
  restoreAll() {
    for (const m of this.#mocks) m.restore();
  }
}

export const mock = new MockTracker();

Object.assign(test, {
  test, it, describe, suite, before, after, beforeEach, afterEach, mock, run, getTestContext,
  snapshot, assert, skip, todo, only, expectFailure,
});

// Reporters for node:test/reporters: async generators over test events.
export function __subscribe(fn) {
  listeners.push(fn);
  reporterOverride = true;
}
export function __formatSpecLine(data, passed) {
  const t = { name: data.name, nesting: data.nesting, duration: data.details.duration_ms,
    skipped: data.skip || false, todoMsg: data.todo, passed, diagnostics: [] };
  return specLine(t);
}

export default test;
`

const testReportersShim = `import { __formatSpecLine } from "node:test";

async function* spec(source) {
  for await (const event of source) {
    if (event.type === "test:pass" || event.type === "test:fail") {
      yield __formatSpecLine(event.data, event.type === "test:pass") + "\n";
    } else if (event.type === "test:summary") {
      const c = event.data.counts;
      for (const k of ["tests", "suites", "pass", "fail", "cancelled", "skipped", "todo"]) yield "ℹ " + k + " " + c[k] + "\n";
      yield "ℹ duration_ms " + event.data.duration_ms + "\n";
    }
  }
}

async function* tap(source) {
  yield "TAP version 13\n";
  const counters = [0];
  for await (const event of source) {
    const d = event.data || {};
    const indent = "    ".repeat(d.nesting || 0);
    if (event.type === "test:start") {
      yield indent + "# Subtest: " + d.name + "\n";
    } else if (event.type === "test:pass" || event.type === "test:fail") {
      const n = d.nesting || 0;
      counters[n] = (counters[n] || 0) + 1;
      counters.length = n + 1;
      let line = indent + (event.type === "test:pass" ? "ok " : "not ok ") + counters[n] + " - " + d.name;
      if (d.skip) line += " # SKIP" + (typeof d.skip === "string" ? " " + d.skip : "");
      else if (d.todo !== undefined) line += " # TODO" + (typeof d.todo === "string" ? " " + d.todo : "");
      yield line + "\n" + indent + "  ---\n" + indent + "  duration_ms: " + d.details.duration_ms + "\n" +
        indent + "  type: '" + d.details.type + "'\n" + indent + "  ...\n";
    } else if (event.type === "test:summary") {
      const c = event.data.counts;
      yield "1.." + (counters[0] || 0) + "\n";
      for (const k of ["tests", "suites", "pass", "fail", "cancelled", "skipped", "todo"]) yield "# " + k + " " + c[k] + "\n";
      yield "# duration_ms " + event.data.duration_ms + "\n";
    }
  }
}

async function* dot(source) {
  let failed = false;
  for await (const event of source) {
    if (event.type === "test:pass") yield ".";
    else if (event.type === "test:fail") { failed = true; yield "X"; }
    else if (event.type === "test:summary") yield "\n";
  }
}

async function* junit(source) {
  yield '<?xml version="1.0" encoding="utf-8"?>\n<testsuites>\n';
  for await (const event of source) {
    if (event.type === "test:pass" || event.type === "test:fail") {
      const d = event.data;
      const name = String(d.name).replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
      yield "\t<testcase name=\"" + name + "\" time=\"" + (d.details.duration_ms / 1000) + "\"" +
        (event.type === "test:fail" ? "><failure/></testcase>\n" : "/>\n");
    }
  }
  yield "</testsuites>\n";
}

async function* lcov(source) {
  for await (const event of source) {}
}

export { spec, tap, dot, junit, lcov };
export default { spec, tap, dot, junit, lcov };
`

func declareTestRunner() {
	registerJSShim("node:test", testRunnerShim)
	registerJSShim("node:test/reporters", testReportersShim)
	registerSchemeOnlyBuiltin("test")
	registerSchemeOnlyBuiltin("test/reporters")
}
