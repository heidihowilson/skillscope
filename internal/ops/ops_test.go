package ops_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/heidihowilson/skillscope/internal/harness"
	"github.com/heidihowilson/skillscope/internal/ops"
	"github.com/heidihowilson/skillscope/internal/scan"
)

func TestCopyRefusesReadOnly(t *testing.T) {
	rec := scan.SkillRecord{Name: "test", Path: "/tmp/test/SKILL.md"}
	ro := harness.Scope{ReadOnly: true, Path: "/tmp/ro"}
	if err := ops.Copy(rec, ro); err == nil {
		t.Error("expected error copying to read-only scope, got nil")
	}
}

func TestMoveRefusesReadOnly(t *testing.T) {
	rec := scan.SkillRecord{Name: "test", Path: "/tmp/test/SKILL.md"}
	ro := harness.Scope{ReadOnly: true, Path: "/tmp/ro"}
	if err := ops.Move(rec, ro); err == nil {
		t.Error("expected error moving to read-only scope, got nil")
	}
}

// TestPluginScopeRefusesCopyAndMove guards the specific case the issue calls
// out: a destination Scope with Kind=Plugin (always ReadOnly) must reject
// both Copy and Move. Plugin scopes are managed by the harness's own
// install/uninstall flow — skillscope must never write into them.
func TestPluginScopeRefusesCopyAndMove(t *testing.T) {
	rec := scan.SkillRecord{Name: "test", Path: "/tmp/test/SKILL.md"}
	plugin := harness.Scope{
		Harness:  "claude-code",
		Kind:     harness.Plugin,
		Path:     "/tmp/plugin-scope",
		ReadOnly: true,
	}
	if err := ops.Copy(rec, plugin); err == nil {
		t.Error("expected error copying into plugin scope, got nil")
	}
	if err := ops.Move(rec, plugin); err == nil {
		t.Error("expected error moving into plugin scope, got nil")
	}
}

func TestCopyAndDelete(t *testing.T) {
	// Set up source.
	srcDir := t.TempDir()
	skillDir := filepath.Join(srcDir, "my-skill")
	if err := os.Mkdir(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(skillDir, "SKILL.md")
	content := "---\nname: my-skill\ndescription: test\n---\n\nBody.\n"
	if err := os.WriteFile(srcPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// Destination scope.
	destDir := t.TempDir()
	dest := harness.Scope{Path: destDir, ReadOnly: false}
	rec := scan.SkillRecord{Name: "my-skill", Path: srcPath}

	if err := ops.Copy(rec, dest); err != nil {
		t.Fatalf("copy: %v", err)
	}
	destPath := filepath.Join(destDir, "my-skill", "SKILL.md")
	if _, err := os.Stat(destPath); err != nil {
		t.Fatalf("expected dest file to exist: %v", err)
	}

	// Source should still exist after copy.
	if _, err := os.Stat(srcPath); err != nil {
		t.Error("copy removed source file")
	}

	// Delete.
	if err := ops.Delete(rec); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(srcPath); !os.IsNotExist(err) {
		t.Error("delete did not remove source file")
	}
}

// TestCopyRefusesSymlinkedSource makes sure ops.copyFile bails out when its
// source is a symlink. Without this guard, a hostile skill dir could plant a
// symlink → /etc/passwd and have skillscope happily copy that anywhere.
func TestCopyRefusesSymlinkedSource(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation on Windows requires elevation")
	}
	srcDir := t.TempDir()
	target := filepath.Join(srcDir, "target.md")
	if err := os.WriteFile(target, []byte("real"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(srcDir, "linky")
	if err := os.Mkdir(linkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(linkDir, "SKILL.md")
	if err := os.Symlink(target, linkPath); err != nil {
		t.Fatal(err)
	}

	destDir := t.TempDir()
	rec := scan.SkillRecord{Name: "linky", Path: linkPath}
	dest := harness.Scope{Path: destDir}

	if err := ops.Copy(rec, dest); err == nil {
		t.Error("expected error copying symlinked source, got nil")
	}
}

func TestMove(t *testing.T) {
	srcDir := t.TempDir()
	skillDir := filepath.Join(srcDir, "mv-skill")
	if err := os.Mkdir(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(srcPath, []byte("---\nname: mv-skill\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	destDir := t.TempDir()
	dest := harness.Scope{Path: destDir}
	rec := scan.SkillRecord{Name: "mv-skill", Path: srcPath}

	if err := ops.Move(rec, dest); err != nil {
		t.Fatalf("move: %v", err)
	}

	destPath := filepath.Join(destDir, "mv-skill", "SKILL.md")
	if _, err := os.Stat(destPath); err != nil {
		t.Fatalf("dest not found after move: %v", err)
	}
	if _, err := os.Stat(srcPath); !os.IsNotExist(err) {
		t.Error("source still exists after move")
	}
}
