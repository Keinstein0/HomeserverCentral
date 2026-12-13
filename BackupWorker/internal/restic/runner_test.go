package restic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type recordedCall struct {
	name string
	args []string
}

type fakeCmd struct {
	calls     []recordedCall
	failFirst map[string]bool
	errByCmd  map[string]error
}

func (f *fakeCmd) Run(_ context.Context, name string, args []string, _ []string) (string, string, error) {
	f.calls = append(f.calls, recordedCall{name: name, args: append([]string(nil), args...)})
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	if f.failFirst != nil && f.failFirst[sub] {
		f.failFirst[sub] = false
		return "", "not initialized", errors.New("exit status 1")
	}
	if f.errByCmd != nil && f.errByCmd[sub] != nil {
		return "", "boom", f.errByCmd[sub]
	}
	return "snapshot abc123 saved", "", nil
}

func TestNewRunnerValidation(t *testing.T) {
	if _, err := NewRunner(Config{Password: "pw"}); err == nil {
		t.Fatal("expected error when Repo is empty")
	}
	if _, err := NewRunner(Config{Repo: "/tmp/repo"}); err == nil {
		t.Fatal("expected error when Password is empty")
	}
}

func TestEnsureRepoInitializesWhenMissing(t *testing.T) {
	fc := &fakeCmd{failFirst: map[string]bool{"cat": true}}
	r, err := NewRunner(Config{Repo: "/tmp/repo", Password: "pw", Cmd: fc})
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}

	if err := r.EnsureRepo(context.Background()); err != nil {
		t.Fatalf("EnsureRepo: %v", err)
	}
	if len(fc.calls) != 2 || fc.calls[0].args[0] != "cat" || fc.calls[1].args[0] != "init" {
		t.Fatalf("expected cat then init, got %+v", fc.calls)
	}
}

func TestBackupForgetAndRestoreArgs(t *testing.T) {
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "sample.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	fc := &fakeCmd{}
	r, err := NewRunner(Config{
		Repo:      "/tmp/repo",
		Password:  "pw",
		KeepDaily: 7,
		Tag:       "tuwunel",
		Cmd:       fc,
	})
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}

	if _, err := r.Backup(context.Background(), []string{srcDir, "/does/not/exist"}); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if err := r.ForgetPrune(context.Background()); err != nil {
		t.Fatalf("ForgetPrune: %v", err)
	}
	if _, err := r.Restore(context.Background(), "", "/restore-target"); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	wantBackup := []string{"backup", "--tag", "tuwunel", srcDir}
	if !reflect.DeepEqual(fc.calls[0].args, wantBackup) {
		t.Fatalf("backup args = %v, want %v", fc.calls[0].args, wantBackup)
	}
	wantForget := []string{"forget", "--tag", "tuwunel", "--keep-daily", "7", "--prune"}
	if !reflect.DeepEqual(fc.calls[1].args, wantForget) {
		t.Fatalf("forget args = %v, want %v", fc.calls[1].args, wantForget)
	}
	wantRestore := []string{"restore", "latest", "--target", "/restore-target"}
	if !reflect.DeepEqual(fc.calls[2].args, wantRestore) {
		t.Fatalf("restore args = %v, want %v", fc.calls[2].args, wantRestore)
	}
}

func TestBackupFailsWhenNoSourcePathsExist(t *testing.T) {
	r, _ := NewRunner(Config{Repo: "/tmp/repo", Password: "pw", Cmd: &fakeCmd{}})
	if _, err := r.Backup(context.Background(), []string{"/definitely/missing/dir"}); err == nil {
		t.Fatal("expected error when no source paths exist")
	}
}
