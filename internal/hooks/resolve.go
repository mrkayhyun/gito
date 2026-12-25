package hooks

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/mrkayhyun/gito/internal/config"
)

// ResolveCommand finds the executable for a hook. Absolute paths are used as
// is. Bare names go through exec.LookPath, and a result found in the current
// directory (exec.ErrDot) is an error. Relative paths with a separator are
// resolved against repoRoot; for repository hooks the real path must stay
// inside the root after symlinks are resolved.
func ResolveCommand(h config.Hook, source config.Source, repoRoot string) (string, error) {
	cmd := h.Command
	if strings.TrimSpace(cmd) == "" {
		return "", errors.New("command is empty")
	}
	if filepath.IsAbs(cmd) {
		return filepath.Clean(cmd), nil
	}
	if !strings.ContainsAny(cmd, `/\`) {
		p, err := exec.LookPath(cmd)
		if err != nil {
			if errors.Is(err, exec.ErrDot) {
				return "", fmt.Errorf("command %q resolves to the current directory and is refused", cmd)
			}
			return "", fmt.Errorf("command %q not found in PATH: %w", cmd, err)
		}
		return p, nil
	}
	if filepath.VolumeName(cmd) != "" || strings.HasPrefix(cmd, "/") || strings.HasPrefix(cmd, `\`) {
		return "", fmt.Errorf("command %q is neither absolute nor repository relative", cmd)
	}
	joined := filepath.Join(repoRoot, filepath.FromSlash(strings.ReplaceAll(cmd, `\`, "/")))
	if source != config.SourceRepo {
		return joined, nil
	}
	real, err := realInside(repoRoot, joined)
	if err != nil {
		return "", fmt.Errorf("command %q: %w", cmd, err)
	}
	return real, nil
}

// ResolveCwd returns the working directory for a hook. An empty cwd means the
// repository root. Repository hooks must use a relative path that stays inside
// the root after symlinks are resolved. User hooks may use absolute paths.
func ResolveCwd(h config.Hook, source config.Source, repoRoot string) (string, error) {
	if h.Cwd == "" {
		return repoRoot, nil
	}
	var dir string
	if filepath.IsAbs(h.Cwd) {
		if source == config.SourceRepo {
			return "", fmt.Errorf("cwd %q: absolute paths are not allowed in repository hooks", h.Cwd)
		}
		dir = filepath.Clean(h.Cwd)
	} else {
		dir = filepath.Join(repoRoot, filepath.FromSlash(strings.ReplaceAll(h.Cwd, `\`, "/")))
	}
	if source == config.SourceRepo {
		real, err := realInside(repoRoot, dir)
		if err != nil {
			return "", fmt.Errorf("cwd %q: %w", h.Cwd, err)
		}
		dir = real
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("cwd %q: %w", h.Cwd, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("cwd %q is not a directory", h.Cwd)
	}
	return dir, nil
}

// realInside resolves symlinks for root and target and requires target to be
// inside root. It returns the resolved target.
func realInside(root, target string) (string, error) {
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	targetReal, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("resolves outside the repository")
	}
	return targetReal, nil
}

// SanitizeDisplay removes terminal control sequences and control characters
// (except tab and newline) so untrusted text cannot manipulate the screen.
func SanitizeDisplay(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c == 0x1b {
			i = skipEscape(s, i)
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == '\t' || r == '\n' {
			b.WriteRune(r)
			continue
		}
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// skipEscape returns the index after the escape sequence starting at s[i].
func skipEscape(s string, i int) int {
	i++ // ESC
	if i >= len(s) {
		return i
	}
	switch s[i] {
	case '[': // CSI: parameters, then a final byte 0x40-0x7e
		i++
		for i < len(s) {
			c := s[i]
			i++
			if c >= 0x40 && c <= 0x7e {
				break
			}
		}
	case ']', 'P', 'X', '^', '_': // OSC, DCS, SOS, PM, APC: until BEL or ST
		i++
		for i < len(s) {
			if s[i] == 0x07 {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
			i++
		}
	default:
		i++ // two-byte sequence
	}
	return i
}
