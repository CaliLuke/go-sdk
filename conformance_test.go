// Copyright 2026 The Go MCP SDK Authors. All rights reserved.
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package gosdk

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConformanceRelativePaths(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil || os.PathSeparator != '/' {
		t.Skip("conformance scripts require a Unix shell")
	}
	for _, role := range []string{"client", "server"} {
		for _, runner := range []string{"npm", "npx"} {
			t.Run(role+"/"+runner, func(t *testing.T) {
				dir, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				// Record arguments from the runner's working directory, without
				// launching a server or downloading the conformance suite.
				stubs := map[string]string{
					"go": `cat > "$3" <<'SH'
#!/bin/sh
case "$0" in
  *-client) printf '%s' "$0" > ran-client ;;
  *-server) exec sleep 25 ;;
esac
SH
chmod +x "$3"`,
					"curl": "exit 0",
					"npm":  "exit 1",
					"npx":  "exit 1",
				}
				stubs[runner] = `printf '%s\n' "$@" > args
while [ "$#" -gt 0 ]; do
 if [ "$1" = --command ]; then
  exec sh -c "$2"
 fi
 shift
done`
				for name, body := range stubs {
					if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
						t.Fatal(err)
					}
				}
				script, err := filepath.Abs("scripts/" + role + "-conformance.sh")
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("bash", script, "--result_dir", "test's out")
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "PATH="+dir+":/usr/bin:/bin")
				out := filepath.Join(dir, "test's out")
				want := map[string]string{"--output-dir": out}
				if role == "client" {
					want["--command"] = `"$MCP_GO_CONFORMANCE_CLIENT"`
				}
				if runner == "npm" {
					cmd.Args = append(cmd.Args, "--conformance_repo", "local repo")
					want["--prefix"] = filepath.Join(dir, "local repo")
					if err := os.Mkdir(want["--prefix"], 0755); err != nil {
						t.Fatal(err)
					}
				}
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, output)
				}
				if role == "client" {
					ran, err := os.ReadFile(filepath.Join(out, "ran-client"))
					if err != nil || string(ran) != filepath.Join(out, "conformance-client") {
						t.Fatalf("client ran as %q: %v", ran, err)
					}
				}
				args, err := os.ReadFile(filepath.Join(out, "args"))
				if err != nil {
					t.Fatal(err)
				}
				for flag, path := range want {
					if !strings.Contains(string(args), flag+"\n"+path+"\n") {
						t.Errorf("expected %s %q, got arguments %q", flag, path, args)
					}
				}
			})
		}
	}
}
