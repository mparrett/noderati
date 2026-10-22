package host

// node:repl - REPLServer over readline.Interface. Input is evaluated with
// indirect eval in the global scope; top-level let/const/class are
// rewritten to var so bindings survive between lines the way they do in
// Node's REPL. Incomplete input (an open block, call or template) is
// buffered until it parses, using the engine's own parser.

const replShim = `import { Interface } from "node:readline";
import util from "node:util";
import fs from "node:fs";
import nodeModule from "node:module";
import * as native from "noderati-internal-cjs";

const REPL_MODE_SLOPPY = Symbol("repl-sloppy");
const REPL_MODE_STRICT = Symbol("repl-strict");
let replCounter = 0;
const indirectEval = eval;

function writer(obj) {
  return util.inspect(obj, writer.options);
}
writer.options = { ...util.inspect.defaultOptions, showProxy: true };

class Recoverable extends SyntaxError {
  constructor(err) {
    super();
    this.err = err;
  }
}

function isValidSyntax(input) {
  return native.syntaxCheck(String(input)) === undefined;
}

// persistDeclarations turns top-level lexical declarations into var ones
// so they outlive the eval that created them.
function persistDeclarations(code) {
  return code
    .replace(/^(\s*)(?:let|const)(\s+)/, "$1var$2")
    .replace(/^(\s*)class\s+([A-Za-z_$][\w$]*)/, "$1var $2 = class $2");
}

function defaultEval(code, context, file, cb) {
  let source = code;
  if (/^\s*\{/.test(source) && /\}\s*$/.test(source) && native.syntaxCheck("(" + source + ")") === undefined) {
    source = "(" + source.trim() + ")";
  }
  const check = native.syntaxCheck(source);
  if (check !== undefined) {
    if (/\bawait\b/.test(source)) return awaitEval(source, cb);
    const err = new SyntaxError(check.message);
    return cb(check.recoverable ? new Recoverable(err) : err);
  }
  let result;
  try {
    if (this && this.replMode === REPL_MODE_STRICT) source = "'use strict'; " + source;
    result = indirectEval(persistDeclarations(source));
  } catch (e) {
    return cb(e);
  }
  cb(null, result);
}

function awaitEval(source, cb) {
  const body = source.trim().replace(/;$/, "");
  let wrapped = "(async () => (" + body + "\n))()";
  if (native.syntaxCheck(wrapped) !== undefined) {
    wrapped = "(async () => {" + persistDeclarations(source) + "\n})()";
    const check = native.syntaxCheck(wrapped);
    if (check !== undefined) {
      const err = new SyntaxError(check.message);
      return cb(check.recoverable ? new Recoverable(err) : err);
    }
  }
  let promise;
  try {
    promise = indirectEval(wrapped);
  } catch (e) {
    return cb(e);
  }
  promise.then((v) => cb(null, v), (e) => cb(e));
}

function validateFunction(v, name) {
  if (typeof v !== "function") {
    const e = new TypeError("The \"" + name + "\" argument must be of type function. Received " + (v === undefined ? "undefined" : "type " + typeof v + " (" + String(v) + ")"));
    e.code = "ERR_INVALID_ARG_TYPE";
    throw e;
  }
}

const kBuffered = Symbol("bufferedCommand");
const kOnLine = Symbol("onLine");
const kFinish = Symbol("finish");

class REPLServer extends Interface {
  constructor(prompt, stream, evalFn, useGlobal, ignoreUndefined, replMode) {
    let options;
    if (prompt !== null && typeof prompt === "object") {
      options = { ...prompt };
      stream = options.stream || options.socket;
      evalFn = options.eval;
      useGlobal = options.useGlobal;
      ignoreUndefined = options.ignoreUndefined;
      prompt = options.prompt;
      replMode = options.replMode;
    } else {
      options = {};
    }
    const input = options.input || (stream ? stream : process.stdin);
    const output = options.output || (stream ? stream : process.stdout);
    const terminal = options.terminal === undefined ? !!(output && output.isTTY) : !!options.terminal;
    super({ input, output, terminal, completer: options.completer, prompt: prompt === undefined ? "> " : prompt, historySize: options.historySize });
    this._initialPrompt = this._prompt;
    this.useColors = options.useColors === undefined ? false : !!options.useColors;
    this.useGlobal = !!useGlobal;
    this.ignoreUndefined = !!ignoreUndefined;
    this.replMode = replMode || REPL_MODE_SLOPPY;
    this.underscoreAssigned = false;
    this.last = undefined;
    this.underscoreErrAssigned = false;
    this.lastError = undefined;
    this.breakEvalOnSigint = !!options.breakEvalOnSigint;
    this.editorMode = false;
    this.writer = options.writer || writer;
    this.eval = evalFn || defaultEval;
    this.commands = Object.create(null);
    this.lines = [];
    this.lines.level = [];
    this[kBuffered] = "";
    defineDefaultCommands(this);
    this.resetContext();

    this.on("line", (line) => this[kOnLine](line));
    this.on("close", () => this.emit("exit"));
    this.displayPrompt();
  }

  get bufferedCommand() { return this[kBuffered]; }

  resetContext() {
    this.context = globalThis;
    if (!this.underscoreAssigned) this.last = undefined;
    this.lines = [];
    this.lines.level = [];
    this.emit("reset", this.context);
  }

  createContext() { return globalThis; }

  clearBufferedCommand() { this[kBuffered] = ""; }

  displayPrompt(preserveCursor) {
    let prompt = this._initialPrompt;
    if (this[kBuffered].length) prompt = "| ";
    const saved = this._prompt;
    this._prompt = prompt;
    super.prompt(preserveCursor);
    this._prompt = saved;
  }

  setPrompt(prompt) {
    this._initialPrompt = prompt;
    super.setPrompt(prompt);
  }

  defineCommand(keyword, cmd) {
    if (typeof cmd === "function") cmd = { action: cmd };
    else validateFunction(cmd && cmd.action, "cmd.action");
    this.commands[keyword] = cmd;
  }

  setupHistory(historyConfig, cb) {
    if (typeof historyConfig === "function") cb = historyConfig;
    if (typeof cb === "function") process.nextTick(cb, null, this);
  }

  [kOnLine](cmd) {
    const trimmed = cmd.trim();
    if (trimmed && trimmed[0] === "." && trimmed[1] !== "." && Number.isNaN(Number.parseFloat(trimmed))) {
      const matches = /^\.([^\s]+)\s*(.*)$/.exec(trimmed);
      const keyword = matches && matches[1];
      const rest = matches && matches[2];
      const command = keyword && this.commands[keyword];
      if (command) {
        command.action.call(this, rest);
        return;
      }
      if (!this[kBuffered]) {
        this.output.write("Invalid REPL keyword\n");
        this.lines.push(cmd);
        this.displayPrompt();
        return;
      }
    }
    const evalCmd = this[kBuffered] + cmd + "\n";
    if (!this[kBuffered] && trimmed === "") {
      this.displayPrompt();
      return;
    }
    const file = "REPL" + ++replCounter;
    this.eval(evalCmd, this.context, file, (e, ret) => this[kFinish](e, ret, cmd, evalCmd));
  }

  [kFinish](e, ret, cmd, evalCmd) {
    if (e && e instanceof Recoverable) {
      this[kBuffered] = evalCmd;
      this.lines.level.push({ line: this.lines.length, depth: 1, isFunction: false });
      this.lines.push(cmd);
      this.displayPrompt();
      return;
    }
    this.clearBufferedCommand();
    this.lines.level = [];
    if (!e) this.lines.push(cmd);
    if (e) {
      this.lastError = e;
      if (!this.underscoreErrAssigned) globalThis._error = e;
      const shown = this.writer === writer && e instanceof Error ? errorText(e) : this.writer(e);
      this.output.write("Uncaught " + shown + "\n");
    } else {
      if (!this.underscoreAssigned) {
        this.last = ret;
        globalThis._ = ret;
      }
      if (!(this.ignoreUndefined && ret === undefined)) this.output.write(this.writer(ret) + "\n");
    }
    this.displayPrompt();
  }
}

function errorText(e) {
  const head = (e.name || "Error") + (e.message ? ": " + e.message : "");
  return head;
}

function defineDefaultCommands(repl) {
  repl.defineCommand("break", {
    help: "Sometimes you get stuck, this gets you out",
    action() {
      this.clearBufferedCommand();
      this.displayPrompt();
    },
  });
  repl.defineCommand("clear", {
    help: repl.useGlobal ? "Alias for .break" : "Break, and also clear the local context",
    action() {
      this.clearBufferedCommand();
      if (!this.useGlobal) {
        this.output.write("Clearing context...\n");
        this.resetContext();
      }
      this.displayPrompt();
    },
  });
  repl.defineCommand("exit", {
    help: "Exit the REPL",
    action() { this.close(); },
  });
  repl.defineCommand("help", {
    help: "Print this help message",
    action() {
      const names = Object.keys(this.commands).sort();
      const width = Math.max(...names.map((n) => n.length));
      for (const name of names) {
        const cmd = this.commands[name];
        this.output.write("." + name + " ".repeat(width - name.length + 3) + (cmd.help || "") + "\n");
      }
      this.output.write("\nPress Ctrl+C to abort current expression, Ctrl+D to exit the REPL\n");
      this.displayPrompt();
    },
  });
  repl.defineCommand("save", {
    help: "Save all evaluated commands in this REPL session to a file",
    action(file) {
      try {
        fs.writeFileSync(file, this.lines.join("\n"));
        this.output.write("Session saved to: " + file + "\n");
      } catch {
        this.output.write("Failed to save: " + file + "\n");
      }
      this.displayPrompt();
    },
  });
  repl.defineCommand("load", {
    help: "Load JS from a file into the REPL session",
    action(file) {
      let data;
      try {
        const stats = fs.statSync(file);
        if (!stats.isFile()) {
          this.output.write("Failed to load: " + file + " is not a valid file\n");
          this.displayPrompt();
          return;
        }
        data = fs.readFileSync(file, "utf8");
      } catch {
        this.output.write("Failed to load: " + file + "\n");
        this.displayPrompt();
        return;
      }
      this.eval(data + "\n", this.context, "REPL" + ++replCounter, (e, ret) => this[kFinish](e, ret, data, data));
    },
  });
  if (repl.terminal) {
    repl.defineCommand("editor", {
      help: "Enter editor mode",
      action() {
        this.editorMode = true;
        this.output.write("// Entering editor mode (Ctrl+D to finish, Ctrl+C to cancel)\n");
      },
    });
  }
}

function start(prompt, source, evalFn, useGlobal, ignoreUndefined, replMode) {
  return new REPLServer(prompt, source, evalFn, useGlobal, ignoreUndefined, replMode);
}

export { start, writer, REPLServer, REPL_MODE_SLOPPY, REPL_MODE_STRICT, Recoverable, isValidSyntax };
const replExports = { start, writer, REPLServer, REPL_MODE_SLOPPY, REPL_MODE_STRICT, Recoverable, isValidSyntax };
let builtinModulesOverride;
Object.defineProperty(replExports, "builtinModules", {
  get() {
    if (builtinModulesOverride !== undefined) return builtinModulesOverride;
    return nodeModule.builtinModules.filter((m) => m[0] !== "_" && !m.startsWith("node:"));
  },
  set(v) { builtinModulesOverride = v; },
  enumerable: false,
  configurable: true,
});
export default replExports;
`

func declareREPL() {
	registerJSShim("repl", replShim)
	registerBuiltinName("repl")
}
