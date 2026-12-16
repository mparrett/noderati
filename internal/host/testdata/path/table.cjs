const path = require("path"); const origCwd = process.cwd(); process.chdir("/");
const inputs = ["", ".", "..", "a", "a\\b", "a/b/", "C:", "C:\\", "C:a", "C:\\a\\..\\..\\b", "c:/A/b", "\\\\srv\\share", "\\\\srv\\share\\x\\..\\y", "\\\\?\\C:\\a", "\\\\.\\pipe\\x", "/a//b/./c/..", "\\", "//", "///a", "a\\..\\..", "file.txt", ".bashrc", "a.b.c", "C:\\dir\\", "\\\\srv", "//srv/share/f.e"];
const out = [];
for (const flavor of ["win32", "posix"]) {
  const p = path[flavor];
  for (const x of inputs) {
    const r = {};
    for (const fn of ["normalize", "isAbsolute", "dirname", "basename", "extname", "parse", "toNamespacedPath", "resolve"]) {
      try { r[fn] = p[fn](x); } catch (e) { r[fn] = "E:" + e.code; }
    }
    r.join = p.join(x, "q", "..", "r"); r.rel = p.relative(x || ".", "C:\\a\\b"); r.rel2 = p.relative("/a/b/c", x || "/");
    r.fmt = p.format(p.parse(x));
    out.push(flavor + " " + JSON.stringify(x) + " " + JSON.stringify(r));
  }
}
out.push(JSON.stringify([path.win32.resolve("D:x", "C:\\a", "y"), path.win32.resolve("C:\\a", "D:b"), path.win32.relative("C:\\a", "D:\\b"), path.win32.relative("\\\\s\\h\\a", "\\\\s\\h\\b"), path.win32.basename("C:\\a\\b.txt", ".txt"), path.posix.basename("/a/b.txt", "b.txt"), path.win32.format({ root: "C:\\", name: "x", ext: "txt" })]));
process.chdir(origCwd);
module.exports = out.join("\n");
if (require.main === module && !process.env.NODERATI_TEST) console.log(module.exports);
