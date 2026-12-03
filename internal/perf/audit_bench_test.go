package perf

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/audit"
	"github.com/TTox-Tech/chitragit/internal/gitx"
)

// BenchmarkInspectTree inspects a committed 5,000-file tree. The plan's
// budget is 200 ms; the PR gate fails when it gets slower than on the base.
func BenchmarkInspectTree(b *testing.B) {
	dir := b.TempDir()
	gitCmd := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+dir,
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitCmd("init", "-q", "-b", "main")
	write := func(p, data string) {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	write(".gitattributes", "*.c filter=x\n")
	for i := range 5000 {
		write(fmt.Sprintf("pkg%02d/sub%02d/file%04d.go", i%50, i%7, i), fmt.Sprintf("package p%d\n", i))
	}
	gitCmd("add", "-A")
	gitCmd("commit", "-q", "-m", "big")
	g, err := gitx.New(gitx.Options{HooksDir: b.TempDir()})
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	for b.Loop() {
		if _, err := audit.InspectTree(ctx, g, "r1", "me/big", dir, "HEAD"); err != nil {
			b.Fatal(err)
		}
	}
}
