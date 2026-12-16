//go:build darwin

package host

import "syscall"

// maxSupplementaryGroups is NGROUPS_MAX: setgroups rejects longer lists.
const maxSupplementaryGroups = 16

// threadCPUTimes is the calling thread's CPU time in microseconds. Darwin
// has no per-thread getrusage; the process's is the closest available.
func threadCPUTimes() (user, system float64) {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return float64(ru.Utime.Sec)*1e6 + float64(ru.Utime.Usec),
		float64(ru.Stime.Sec)*1e6 + float64(ru.Stime.Usec)
}

// availableMemory is libuv's uv_get_available_memory: free memory, as
// there are no cgroup limits on darwin.
func availableMemory() uint64 { return sysFreeMem() }

// constrainedMemory is uv_get_constrained_memory: 0 means no limit.
func constrainedMemory() uint64 { return 0 }

// sysSeteuid sets the effective uid.
func sysSeteuid(uid int) error { return syscall.Seteuid(uid) }
func sysSetegid(gid int) error { return syscall.Setegid(gid) }
