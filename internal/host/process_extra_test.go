package host

import "testing"

// Expected values captured from real Node (v26) running the same script
// (undefined entries appear as null after JSON.stringify).
func TestProcessExtraMembers(t *testing.T) {
	got := runScriptString(t, `
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
const out = [];
out.push(typeof process.uptime(), process.uptime() < 60, process.ppid > 0, Object.keys(process.release), process.release.name);
out.push(Object.keys(process.config), Object.keys(process.resourceUsage()).length, Object.keys(process.threadCpuUsage()));
out.push(typeof process.availableMemory(), typeof process.constrainedMemory());
out.push(process.getBuiltinModule("fs") === fs, process.getBuiltinModule("node:os") === os, process.getBuiltinModule("nope"), process.getBuiltinModule("test"));
try { process.getBuiltinModule(1); } catch (e) { out.push(e.code, e.message); }
try { process.binding("nope"); } catch (e) { out.push(e.message); }
try { process.dlopen({}, "/x.node"); } catch (e) { out.push(e.message); }
out.push(process.hasUncaughtExceptionCaptureCallback());
process.setUncaughtExceptionCaptureCallback(() => {});
out.push(process.hasUncaughtExceptionCaptureCallback());
try { process.setUncaughtExceptionCaptureCallback(() => {}); } catch (e) { out.push(e.code); }
process.setUncaughtExceptionCaptureCallback(null);
try { process.setuid({}); } catch (e) { out.push(e.code, e.message); }
try { process.setuid("nosuchuser_zz"); } catch (e) { out.push(e.code, e.message); }
out.push(process.ref(), process.unref(), process.getActiveResourcesInfo().length);
out.push(Object.keys(process.finalization), Object.keys(process.report.getReport()).length);
out.push(process.allowedNodeEnvironmentFlags.has("--max-old-space-size"), process.debugPort, process.sourceMapsEnabled, process.domain);
process.setSourceMapsEnabled(true);
out.push(process.sourceMapsEnabled);
try { process.setSourceMapsEnabled(1); } catch (e) { out.push(e.code, e.message); }
const tmp = fs.realpathSync(os.tmpdir());
const dir = path.join(tmp, "pm-" + process.pid + "-" + Date.now()); fs.mkdirSync(dir);
fs.writeFileSync(path.join(dir, "f.txt"), "x");
fs.writeFileSync(path.join(dir, ".env"), "PM_A=1\nPM_B=\"q v\"\nHOME=nope\n");
const cwd = process.cwd();
process.chdir(dir);
out.push(process.cwd() === dir, fs.readFileSync("f.txt", "utf8"));
process.loadEnvFile();
out.push(process.env.PM_A, process.env.PM_B, process.env.HOME !== "nope");
try { process.chdir(5); } catch (e) { out.push(e.code, e.message); }
try { process.chdir(path.join(dir, "missing")); } catch (e) { out.push(e.code, e.syscall, e.path === dir, e.message === "ENOENT: no such file or directory, chdir '" + dir + "' -> '" + path.join(dir, "missing") + "'"); }
process.chdir(cwd);
try { process.emitWarning(5); } catch (e) { out.push(e.code); }
JSON.stringify(out)
`)
	want := `["number",true,true,["name","sourceUrl","headersUrl"],"node",["variables","target_defaults"],16,["user","system"],"number","number",true,true,null,null,"ERR_INVALID_ARG_TYPE","The \"id\" argument must be of type string. Received type number (1)","No such module: nope","Cannot convert undefined or null to object",false,true,"ERR_UNCAUGHT_EXCEPTION_CAPTURE_ALREADY_SET","ERR_INVALID_ARG_TYPE","The \"id\" argument must be one of type number or string. Received an instance of Object","ERR_UNKNOWN_CREDENTIAL","User identifier does not exist: nosuchuser_zz",null,null,0,["register","registerBeforeExit","unregister"],11,true,9229,false,null,true,"ERR_INVALID_ARG_TYPE","The \"enabled\" argument must be of type boolean. Received type number (1)",true,"x","1","q v",true,"ERR_INVALID_ARG_TYPE","The \"directory\" argument must be of type string. Received type number (5)","ENOENT","chdir",true,true,"ERR_INVALID_ARG_TYPE"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
