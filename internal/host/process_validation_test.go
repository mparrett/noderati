package host

import "testing"

// process members validate their arguments and behave like Node's:
// hrtime, cpuUsage, kill, umask and exitCode errors, emitWarning's single
// trace hint, features.typescript, Symbol.toStringTag. Expected output
// from real Node v26.
func TestProcessValidationMatchesNode(t *testing.T) {
	got := runScriptString(t, `const done = new Promise((r) => { globalThis.__done = r; });
const out = [];
const t = (f) => { try { return f(); } catch (e) { return "E:" + e.code + ":" + e.message; } };
out.push(typeof process.hrtime(), process.hrtime([0, 0]).length, typeof process.hrtime.bigint(), t(() => process.hrtime(5)), t(() => process.hrtime([1])));
out.push(Object.keys(process.memoryUsage()).join(), typeof process.memoryUsage.rss(), Object.keys(process.cpuUsage()).join(), t(() => process.cpuUsage({ user: -1, system: 0 })));
out.push(process.emitWarning.length, t(() => process.kill(process.pid, 0)), t(() => process.kill(-999999999, 0)), t(() => process.kill(process.pid, "SIGNOPE")), t(() => process.kill("x")));
out.push(process.argv0.length > 0, process.title.length > 0, typeof process.umask(), t(() => process.umask("8")), process.arch, process.platform, typeof process.version, process.versions.node.split(".").length);
out.push(process.exitCode, t(() => { process.exitCode = "x"; }), process.exitCode, t(() => { process.exitCode = 1.5; }));
process.exitCode = undefined;
out.push(process.listenerCount("exit"), typeof process.binding, process.features.typescript, typeof process.getuid(), process.allowedNodeEnvironmentFlags.size > 50, Object.prototype.toString.call(process), process.release.name, typeof process.stdout.write, process.stdout.fd, process.stderr.fd, process.stdin.fd);
const w = []; process.on("warning", (x) => w.push([x.name, x.message, x.code])); process.emitWarning("hi", "CustomWarning", "C1"); process.emitWarning(new Error("e1")); process.emitWarning("dep", { type: "DeprecationWarning", code: "DEP0" });
setImmediate(() => { out.push(w); globalThis.__done(JSON.stringify(out)); });

const result = await done;
result
`)
	if want := `["object",2,"bigint","E:ERR_INVALID_ARG_TYPE:The \"time\" argument must be an instance of Array. Received type number (5)","E:ERR_OUT_OF_RANGE:The value of \"time\" is out of range. It must be 2. Received 1","rss,heapTotal,heapUsed,external,arrayBuffers","number","user,system","E:ERR_INVALID_ARG_VALUE:The property 'prevValue.user' is invalid. Received -1",4,true,"E:ESRCH:kill ESRCH","E:ERR_UNKNOWN_SIGNAL:Unknown signal: SIGNOPE","E:ERR_INVALID_ARG_TYPE:The \"pid\" argument must be of type number. Received type string ('x')",true,true,"number","E:ERR_INVALID_ARG_VALUE:The argument 'mask' must be a 32-bit unsigned integer or an octal string. Received '8'","arm64","darwin","string",3,null,"E:ERR_INVALID_ARG_TYPE:The \"code\" argument must be of type number. Received type string ('x')",null,"E:ERR_OUT_OF_RANGE:The value of \"code\" is out of range. It must be an integer. Received 1.5",0,"function","strip","number",true,"[object process]","node","function",1,2,0,[["CustomWarning","hi","C1"],["Error","e1",null],["DeprecationWarning","dep","DEP0"]]]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
