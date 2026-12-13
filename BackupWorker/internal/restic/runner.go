// Package restic wraps the `restic` CLI for initializing repositories,
// creating deduplicated encrypted backups, pruning old snapshots, and
// performing manual CLI-only restores.
package restic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// CommandRunner executes external commands; swapped out in unit tests.
type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, env []string) (stdout, stderr string, err error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args []string, env []string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// Config configures a Restic Runner.
type Config struct {
	Binary    string
	Repo      string
	Password  string
	KeepDaily int
	Tag       string
	Cmd       CommandRunner
}

// Runner executes restic operations against a single repository.
type Runner struct {
	binary    string
	repo      string
	password  string
	keepDaily int
	tag       string
	cmd       CommandRunner
}

// NewRunner validates cfg and returns a Runner.
func NewRunner(cfg Config) (*Runner, error) {
	repo := strings.TrimSpace(cfg.Repo)
	if repo == "" {
		return nil, errors.New("restic: RESTIC_REPOSITORY is required")
	}
	password := strings.TrimSpace(cfg.Password)
	if password == "" {
		return nil, errors.New("restic: RESTIC_PASSWORD is required")
	}
	bin := strings.TrimSpace(cfg.Binary)
	if bin == "" {
		bin = "restic"
	}
	keepDaily := cfg.KeepDaily
	if keepDaily <= 0 {
		keepDaily = 7
	}
	tag := strings.TrimSpace(cfg.Tag)
	if tag == "" {
		tag = "tuwunel"
	}
	cmd := cfg.Cmd
	if cmd == nil {
		cmd = execRunner{}
	}
	return &Runner{
		binary:    bin,
		repo:      repo,
		password:  password,
		keepDaily: keepDaily,
		tag:       tag,
		cmd:       cmd,
	}, nil
}

func (r *Runner) env() []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		if strings.HasPrefix(kv, "RESTIC_REPOSITORY=") || strings.HasPrefix(kv, "RESTIC_PASSWORD=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "RESTIC_REPOSITORY="+r.repo, "RESTIC_PASSWORD="+r.password)
	return out
}

// EnsureRepo checks whether the repository is initialized and runs `restic init`
// if not.
func (r *Runner) EnsureRepo(ctx context.Context) error {
	_, _, err := r.cmd.Run(ctx, r.binary, []string{"cat", "config"}, r.env())
	if err == nil {
		return nil
	}
	_, stderr, initErr := r.cmd.Run(ctx, r.binary, []string{"init"}, r.env())
	if initErr != nil {
		return fmt.Errorf("restic init failed: %w (%s)", initErr, strings.TrimSpace(stderr))
	}
	return nil
}

// Backup runs `restic backup` across all existing paths in `paths` and returns
// trimmed stdout on success.
func (r *Runner) Backup(ctx context.Context, paths []string) (string, error) {
	existing := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			existing = append(existing, p)
		}
	}
	if len(existing) == 0 {
		return "", fmt.Errorf("restic: none of the configured backup source paths exist: %v", paths)
	}

	args := append([]string{"backup", "--tag", r.tag}, existing...)
	stdout, stderr, err := r.cmd.Run(ctx, r.binary, args, r.env())
	if err != nil {
		return "", fmt.Errorf("restic backup failed: %w (%s)", err, strings.TrimSpace(stderr))
	}
	return strings.TrimSpace(stdout), nil
}

// ForgetPrune enforces daily snapshot retention and prunes unreferenced packs.
func (r *Runner) ForgetPrune(ctx context.Context) error {
	args := []string{
		"forget",
		"--tag", r.tag,
		"--keep-daily", strconv.Itoa(r.keepDaily),
		"--prune",
	}
	_, stderr, err := r.cmd.Run(ctx, r.binary, args, r.env())
	if err != nil {
		return fmt.Errorf("restic forget --prune failed: %w (%s)", err, strings.TrimSpace(stderr))
	}
	return nil
}

// Restore restores snapshotID (default "latest") into targetDir. Intended only
// for manual CLI invocation, never exposed over HTTP or NATS.
func (r *Runner) Restore(ctx context.Context, snapshotID, targetDir string) (string, error) {
	snap := strings.TrimSpace(snapshotID)
	if snap == "" {
		snap = "latest"
	}
	target := strings.TrimSpace(targetDir)
	if target == "" {
		return "", errors.New("restic: restore target directory is required")
	}
	args := []string{"restore", snap, "--target", target}
	stdout, stderr, err := r.cmd.Run(ctx, r.binary, args, r.env())
	if err != nil {
		return "", fmt.Errorf("restic restore failed: %w (%s)", err, strings.TrimSpace(stderr))
	}
	return strings.TrimSpace(stdout), nil
}
