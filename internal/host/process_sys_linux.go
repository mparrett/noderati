//go:build linux

package host

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// maxSupplementaryGroups is NGROUPS_MAX: setgroups rejects longer lists.
const maxSupplementaryGroups = 65536

// threadCPUTimes is the calling thread's CPU time in microseconds.
func threadCPUTimes() (user, system float64) {
	var ru unix.Rusage
	_ = unix.Getrusage(unix.RUSAGE_THREAD, &ru)
	return float64(ru.Utime.Sec)*1e6 + float64(ru.Utime.Usec),
		float64(ru.Stime.Sec)*1e6 + float64(ru.Stime.Usec)
}

// constrainedMemory is uv_get_constrained_memory: the cgroup memory limit
// (v2 memory.max, then v1 memory.limit_in_bytes), 0 when unlimited.
func constrainedMemory() uint64 {
	for _, path := range []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		s := strings.TrimSpace(string(data))
		if s == "max" {
			return 0
		}
		if n, err := strconv.ParseUint(s, 10, 64); err == nil {
			if n >= 1<<62 {
				return 0
			}
			return n
		}
	}
	return 0
}

// availableMemory is uv_get_available_memory: free memory, capped by what
// the cgroup limit still leaves.
func availableMemory() uint64 {
	free := sysFreeMem()
	limit := constrainedMemory()
	if limit == 0 {
		return free
	}
	used := uint64(0)
	for _, path := range []string{"/sys/fs/cgroup/memory.current", "/sys/fs/cgroup/memory/memory.usage_in_bytes"} {
		if data, err := os.ReadFile(path); err == nil {
			if n, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64); err == nil {
				used = n
				break
			}
		}
	}
	if used >= limit {
		return 0
	}
	if left := limit - used; left < free {
		return left
	}
	return free
}

// sysSeteuid sets the effective uid (x/sys/unix has no Seteuid on linux).
func sysSeteuid(uid int) error { return unix.Setresuid(-1, uid, -1) }
func sysSetegid(gid int) error { return unix.Setresgid(-1, gid, -1) }
