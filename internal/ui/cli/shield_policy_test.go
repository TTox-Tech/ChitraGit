package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// shield deny, status and allow --undo on a repo of the archive, end to end.
func TestShieldDecisionCommands(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	if code, _, errOut := run(t, "init", root); code != 0 {
		t.Fatalf("init: %d %s", code, errOut)
	}
	repo := filepath.Join(root, "acme", "app")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", repo, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Skip("git not available:", err, string(out))
	}
	t.Chdir(root)
	if code, _, errOut := run(t, "scan"); code != 0 {
		t.Fatalf("scan: %d %s", code, errOut)
	}

	code, out, errOut := run(t, "shield", "deny", "acme/app", "--reason", "not ours")
	if code != 0 || !strings.Contains(out, "acme/app is held") {
		t.Fatalf("deny: %d %q %q", code, out, errOut)
	}
	code, out, _ = run(t, "--json", "shield", "status")
	var st struct {
		Overrides []struct{ Path, Decision, Reason string }
		Held      []struct{ Path string }
	}
	if code != 0 || json.Unmarshal([]byte(out), &st) != nil || len(st.Overrides) != 1 || st.Overrides[0].Reason != "not ours" ||
		len(st.Held) != 1 || st.Held[0].Path != "acme/app" {
		t.Fatalf("status: %d %s", code, out)
	}
	if code, out, _ = run(t, "shield", "deny", "acme/app", "--undo"); code != 0 || !strings.Contains(out, "follows the [shield] policy") {
		t.Fatalf("undo: %d %q", code, out)
	}
	if code, out, _ = run(t, "shield", "status"); code != 0 || !strings.Contains(out, "Held repos (0)") {
		t.Fatalf("status after undo: %d %q", code, out)
	}
	if code, _, _ = run(t, "shield", "allow", "acme/nothing"); code == 0 {
		t.Error("allowed a repo that is not there")
	}
	// Nothing in the quarantine: release says so and never prompts.
	if code, _, errOut = run(t, "shield", "release", "acme/app", "--yes"); code == 0 || !strings.Contains(errOut, "nothing in the quarantine") {
		t.Fatalf("release: %d %q", code, errOut)
	}
}
