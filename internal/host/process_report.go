package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nooga/paserati/pkg/vm"
)

// omap is a JSON object that keeps its keys in the order given, so
// objects built from it enumerate the way Node's do.
type omap []any // alternating key, value

func (m omap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i := 0; i+1 < len(m); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(m[i].(string))
		b.Write(k)
		b.WriteByte(':')
		v, err := json.Marshal(m[i+1])
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (m omap) set(key string, value any) omap {
	for i := 0; i+1 < len(m); i += 2 {
		if m[i] == key {
			m[i+1] = value
			return m
		}
	}
	return append(m, key, value)
}

// jsonToValue turns a Go value into a JS value through JSON.parse.
func jsonToValue(vmInst *vm.VM, v any) vm.Value {
	data, err := json.Marshal(v)
	if err != nil {
		return vm.Undefined
	}
	parsed, err := vmInst.Call(jsGlobalMethod(vmInst, "JSON", "parse"), vm.Undefined, []vm.Value{vm.NewString(string(data))})
	if err != nil {
		return vm.Undefined
	}
	return parsed
}

// processConfig is process.config: the build configuration Node reports,
// with the values that describe this host.
func processConfig(vmInst *vm.VM) vm.Value {
	arch := nodeArch(runtime.GOARCH)
	return jsonToValue(vmInst, omap{
		"variables", omap{
			"asan", 0,
			"coverage", false,
			"debug_node", false,
			"host_arch", arch,
			"icu_small", false,
			"llvm_version", "0.0",
			"napi_build_version", "10",
			"node_module_version", 127,
			"node_prefix", "/usr/local",
			"node_shared", false,
			"node_shared_openssl", false,
			"node_use_amaro", false,
			"node_use_openssl", true,
			"node_use_v8_platform", true,
			"shlib_suffix", "so",
			"target_arch", arch,
			"v8_enable_i18n_support", 1,
			"v8_enable_inspector", 0,
			"v8_no_strict_aliasing", 1,
			"v8_optimized_debug", 1,
			"v8_promise_internal_field_count", 1,
			"v8_use_siphash", 1,
			"want_separate_host_toolset", 0,
		},
		"target_defaults", omap{
			"cflags", []any{},
			"default_configuration", "Release",
			"defines", []any{},
			"include_dirs", []any{},
			"libraries", []any{},
		},
	})
}

func nodeArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x64"
	case "386":
		return "ia32"
	}
	return goarch
}

// processReport is process.report: getReport() carries every section
// Node's diagnostic report has (the header and resource numbers filled
// in from this process, the V8/libuv-specific ones minimal).
func processReport(vmInst *vm.VM, proc *vm.PlainObject) vm.Value {
	report := newObject(vmInst)
	build := func(errVal vm.Value, trigger, filename string) omap {
		cwd, _ := os.Getwd()
		host, _ := os.Hostname()
		version := ""
		if v, ok := proc.GetOwn("version"); ok {
			version = v.ToString()
		}
		argv := []any{}
		if a, ok := proc.GetOwn("argv"); ok && a.IsArray() {
			for i := 0; i < a.AsArray().Length(); i++ {
				argv = append(argv, a.AsArray().Get(i).ToString())
			}
		}
		now := time.Now()
		env := omap{}
		for _, kv := range os.Environ() {
			if k, v, ok := strings.Cut(kv, "="); ok {
				env = append(env, k, v)
			}
		}
		var ru syscall.Rusage
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
		user := float64(ru.Utime.Sec) + float64(ru.Utime.Usec)/1e6
		system := float64(ru.Stime.Sec) + float64(ru.Stime.Usec)/1e6
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		stack := omap{"message", "No stack.", "stack", []any{"Unavailable."}}
		if errVal.Type() == vm.TypeObject {
			msg, _ := vmInst.GetProperty(errVal, "message")
			st, _ := vmInst.GetProperty(errVal, "stack")
			lines := strings.Split(st.ToString(), "\n")
			stack = omap{"message", msg.ToString(), "stack", lines}
		}
		var file any
		if filename != "" {
			file = filename
		}
		return omap{
			"header", omap{
				"reportVersion", 5,
				"event", "JavaScript API",
				"trigger", trigger,
				"filename", file,
				"dumpEventTime", now.Format("2006-01-02T15:04:05Z"),
				"dumpEventTimeStamp", strconv.FormatInt(now.UnixMilli(), 10),
				"processId", os.Getpid(),
				"threadId", 0,
				"cwd", cwd,
				"commandLine", argv,
				"nodejsVersion", version,
				"wordSize", 64,
				"arch", nodeArch(runtime.GOARCH),
				"platform", runtime.GOOS,
				"componentVersions", omap{"node", strings.TrimPrefix(version, "v")},
				"release", omap{"name", "node"},
				"osName", runtime.GOOS,
				"host", host,
				"cpus", []any{},
				"networkInterfaces", []any{},
			},
			"javascriptStack", stack,
			"javascriptHeap", omap{
				"totalMemory", ms.HeapSys,
				"totalCommittedMemory", ms.HeapInuse,
				"usedMemory", ms.HeapAlloc,
				"availableMemory", ms.HeapSys - ms.HeapInuse,
				"memoryLimit", ms.Sys,
				"heapSpaces", omap{},
			},
			"nativeStack", []any{},
			"resourceUsage", omap{
				"rss", processRSS(),
				"userCpuSeconds", user,
				"kernelCpuSeconds", system,
				"cpuConsumptionPercent", 0,
			},
			"uvthreadResourceUsage", omap{"userCpuSeconds", user, "kernelCpuSeconds", system},
			"libuv", []any{},
			"workers", []any{},
			"environmentVariables", env,
			"userLimits", omap{},
			"sharedObjects", []any{},
		}
	}
	report.SetOwn("writeReport", vm.NewNativeFunction(2, false, "writeReport", func(args []vm.Value) (vm.Value, error) {
		file, errVal := argAt(args, 0), argAt(args, 1)
		if file.Type() == vm.TypeObject {
			file, errVal = vm.Undefined, file
		}
		now := time.Now()
		name := fmt.Sprintf("report.%s.%d.0.001.json", now.Format("20060102.150405"), os.Getpid())
		if file.IsString() {
			name = file.ToString()
		} else if f, ok := report.GetOwn("filename"); ok && f.ToString() != "" {
			name = f.ToString()
		}
		if dir, ok := report.GetOwn("directory"); ok && dir.ToString() != "" && !filepath.IsAbs(name) {
			name = filepath.Join(dir.ToString(), name)
		}
		data, _ := json.MarshalIndent(build(errVal, "API", name), "", "  ")
		if err := os.WriteFile(name, data, 0o644); err != nil {
			return vm.Undefined, wrapFsErr(vmInst, "open", name, err)
		}
		fmt.Fprintf(os.Stderr, "\nWriting Node.js report to file: %s\nNode.js report completed\n", filepath.Base(name))
		return vm.NewString(filepath.Base(name)), nil
	}))
	report.SetOwn("getReport", vm.NewNativeFunction(1, false, "getReport", func(args []vm.Value) (vm.Value, error) {
		return jsonToValue(vmInst, build(argAt(args, 0), "GetReport", "")), nil
	}))
	report.SetOwn("directory", vm.NewString(""))
	report.SetOwn("filename", vm.NewString(""))
	report.SetOwn("compact", vm.False)
	report.SetOwn("excludeNetwork", vm.False)
	report.SetOwn("signal", vm.NewString("SIGUSR2"))
	report.SetOwn("reportOnFatalError", vm.False)
	report.SetOwn("reportOnSignal", vm.False)
	report.SetOwn("reportOnUncaughtException", vm.False)
	report.SetOwn("excludeEnv", vm.False)
	return vm.NewValueFromPlainObject(report)
}
