package host

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"

	"github.com/nooga/paserati/pkg/driver"
)

type constEntry struct {
	Name  string
	Value int
}

// fsConstantEntries is the shared list behind both `fs.constants` and the
// standalone (deprecated) `constants` module, in Node's order with this
// platform's values.
func fsConstantEntries() []constEntry {
	entries := []constEntry{
		{"UV_FS_SYMLINK_DIR", 1},
		{"UV_FS_SYMLINK_JUNCTION", 2},
		{"O_RDONLY", syscall.O_RDONLY},
		{"O_WRONLY", syscall.O_WRONLY},
		{"O_RDWR", syscall.O_RDWR},
		{"UV_DIRENT_UNKNOWN", 0},
		{"UV_DIRENT_FILE", 1},
		{"UV_DIRENT_DIR", 2},
		{"UV_DIRENT_LINK", 3},
		{"UV_DIRENT_FIFO", 4},
		{"UV_DIRENT_SOCKET", 5},
		{"UV_DIRENT_CHAR", 6},
		{"UV_DIRENT_BLOCK", 7},
		{"S_IFMT", syscall.S_IFMT},
		{"S_IFREG", syscall.S_IFREG},
		{"S_IFDIR", syscall.S_IFDIR},
		{"S_IFCHR", syscall.S_IFCHR},
		{"S_IFBLK", syscall.S_IFBLK},
		{"S_IFIFO", syscall.S_IFIFO},
		{"S_IFLNK", syscall.S_IFLNK},
		{"S_IFSOCK", syscall.S_IFSOCK},
		{"O_CREAT", syscall.O_CREAT},
		{"O_EXCL", syscall.O_EXCL},
		{"UV_FS_O_FILEMAP", 0},
		{"O_NOCTTY", syscall.O_NOCTTY},
		{"O_TRUNC", syscall.O_TRUNC},
		{"O_APPEND", syscall.O_APPEND},
		{"O_DIRECTORY", syscall.O_DIRECTORY},
	}
	entries = append(entries, platformOpenFlags()...)
	entries = append(entries, []constEntry{
		{"S_IRWXU", 0o700}, {"S_IRUSR", 0o400}, {"S_IWUSR", 0o200}, {"S_IXUSR", 0o100},
		{"S_IRWXG", 0o70}, {"S_IRGRP", 0o40}, {"S_IWGRP", 0o20}, {"S_IXGRP", 0o10},
		{"S_IRWXO", 0o7}, {"S_IROTH", 0o4}, {"S_IWOTH", 0o2}, {"S_IXOTH", 0o1},
		{"F_OK", 0}, {"R_OK", 4}, {"W_OK", 2}, {"X_OK", 1},
		{"UV_FS_COPYFILE_EXCL", 1}, {"COPYFILE_EXCL", 1},
		{"UV_FS_COPYFILE_FICLONE", 2}, {"COPYFILE_FICLONE", 2},
		{"UV_FS_COPYFILE_FICLONE_FORCE", 4}, {"COPYFILE_FICLONE_FORCE", 4},
	}...)
	return entries
}

// platformOpenFlags: O_SYMLINK exists only on Darwin/BSD (packages such as
// graceful-fs feature-detect it), O_NOATIME/O_DIRECT only on Linux.
func platformOpenFlags() []constEntry {
	out := []constEntry{{"O_NOFOLLOW", syscall.O_NOFOLLOW}, {"O_SYNC", syscall.O_SYNC}, {"O_DSYNC", syscall.O_DSYNC}}
	switch runtime.GOOS {
	case "darwin":
		out = append(out, constEntry{"O_SYMLINK", 0x200000})
	case "linux":
		out = append(out, constEntry{"O_DIRECT", 0x4000}, constEntry{"O_NOATIME", 0x40000})
	}
	return append(out, constEntry{"O_NONBLOCK", syscall.O_NONBLOCK})
}

// cryptoConstantEntries are crypto.constants as Node (OpenSSL 3) has them.
var cryptoConstantEntries = []constEntry{
	{"OPENSSL_VERSION_NUMBER", 811597856},
	{"SSL_OP_ALL", 2147485776}, {"SSL_OP_ALLOW_NO_DHE_KEX", 1024}, {"SSL_OP_ALLOW_UNSAFE_LEGACY_RENEGOTIATION", 262144},
	{"SSL_OP_CIPHER_SERVER_PREFERENCE", 4194304}, {"SSL_OP_CISCO_ANYCONNECT", 32768}, {"SSL_OP_COOKIE_EXCHANGE", 8192},
	{"SSL_OP_CRYPTOPRO_TLSEXT_BUG", 2147483648}, {"SSL_OP_DONT_INSERT_EMPTY_FRAGMENTS", 2048},
	{"SSL_OP_LEGACY_SERVER_CONNECT", 4}, {"SSL_OP_NO_COMPRESSION", 131072}, {"SSL_OP_NO_ENCRYPT_THEN_MAC", 524288},
	{"SSL_OP_NO_QUERY_MTU", 4096}, {"SSL_OP_NO_RENEGOTIATION", 1073741824},
	{"SSL_OP_NO_SESSION_RESUMPTION_ON_RENEGOTIATION", 65536}, {"SSL_OP_NO_SSLv2", 0}, {"SSL_OP_NO_SSLv3", 33554432},
	{"SSL_OP_NO_TICKET", 16384}, {"SSL_OP_NO_TLSv1", 67108864}, {"SSL_OP_NO_TLSv1_1", 268435456},
	{"SSL_OP_NO_TLSv1_2", 134217728}, {"SSL_OP_NO_TLSv1_3", 536870912}, {"SSL_OP_PRIORITIZE_CHACHA", 2097152},
	{"SSL_OP_TLS_ROLLBACK_BUG", 8388608},
	{"ENGINE_METHOD_RSA", 1}, {"ENGINE_METHOD_DSA", 2}, {"ENGINE_METHOD_DH", 4}, {"ENGINE_METHOD_RAND", 8},
	{"ENGINE_METHOD_EC", 2048}, {"ENGINE_METHOD_CIPHERS", 64}, {"ENGINE_METHOD_DIGESTS", 128},
	{"ENGINE_METHOD_PKEY_METHS", 512}, {"ENGINE_METHOD_PKEY_ASN1_METHS", 1024}, {"ENGINE_METHOD_ALL", 65535},
	{"ENGINE_METHOD_NONE", 0},
	{"DH_CHECK_P_NOT_SAFE_PRIME", 2}, {"DH_CHECK_P_NOT_PRIME", 1}, {"DH_UNABLE_TO_CHECK_GENERATOR", 4},
	{"DH_NOT_SUITABLE_GENERATOR", 8},
	{"RSA_PKCS1_PADDING", 1}, {"RSA_NO_PADDING", 3}, {"RSA_PKCS1_OAEP_PADDING", 4}, {"RSA_X931_PADDING", 5},
	{"RSA_PKCS1_PSS_PADDING", 6}, {"RSA_PSS_SALTLEN_DIGEST", -1}, {"RSA_PSS_SALTLEN_MAX_SIGN", -2},
	{"RSA_PSS_SALTLEN_AUTO", -2},
}

const nodeDefaultCipherList = "TLS_AES_256_GCM_SHA384:TLS_CHACHA20_POLY1305_SHA256:TLS_AES_128_GCM_SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-AES256-GCM-SHA384:DHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-SHA256:DHE-RSA-AES128-SHA256:ECDHE-RSA-AES256-SHA384:DHE-RSA-AES256-SHA384:ECDHE-RSA-AES256-SHA256:DHE-RSA-AES256-SHA256:HIGH:!aNULL:!eNULL:!EXPORT:!DES:!RC4:!MD5:!PSK:!SRP:!CAMELLIA"

// declareConstants registers the legacy `constants` module: like Node,
// os.constants' dlopen, errno, priority and signal groups, then
// fs.constants, then crypto.constants, flattened into one object (built
// as JS source so the key order matches Node's).
func declareConstants(_ *driver.Paserati) {
	var entries []constEntry
	for _, kv := range sysDlopenConstants {
		entries = append(entries, constEntry{kv.name, kv.value})
	}
	for _, name := range nodeErrnoNames {
		if v, ok := sysErrno[name]; ok {
			entries = append(entries, constEntry{name, int(v)})
		}
	}
	entries = append(entries, constEntry{"PRIORITY_LOW", 19}, constEntry{"PRIORITY_BELOW_NORMAL", 10},
		constEntry{"PRIORITY_NORMAL", 0}, constEntry{"PRIORITY_ABOVE_NORMAL", -7}, constEntry{"PRIORITY_HIGH", -14},
		constEntry{"PRIORITY_HIGHEST", -20})
	for _, name := range sysSignalNames {
		if s, ok := sysSignalNumber(name); ok {
			entries = append(entries, constEntry{name, int(s)})
		}
	}
	entries = append(entries, fsConstantEntries()...)
	entries = append(entries, cryptoConstantEntries...)
	var b strings.Builder
	b.WriteString("const constants = {\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "  %s: %d,\n", e.Name, e.Value)
	}
	fmt.Fprintf(&b, "  defaultCoreCipherList: %q,\n", nodeDefaultCipherList)
	for _, e := range []constEntry{{"TLS1_VERSION", 769}, {"TLS1_1_VERSION", 770}, {"TLS1_2_VERSION", 771},
		{"TLS1_3_VERSION", 772}, {"POINT_CONVERSION_COMPRESSED", 2}, {"POINT_CONVERSION_UNCOMPRESSED", 4},
		{"POINT_CONVERSION_HYBRID", 6}} {
		fmt.Fprintf(&b, "  %s: %d,\n", e.Name, e.Value)
	}
	b.WriteString("};\nexport default constants;\n")
	registerJSShim("constants", b.String())
}
