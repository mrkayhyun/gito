package hooks

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is re-executed by the tests below; it is not a real test.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("GITO_HELPER_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "args":
		for _, a := range os.Args[1:] {
			if a == "--" {
				continue
			}
			fmt.Printf("[%s]\n", a)
		}
	case "env":
		fmt.Printf("secret=%q\n", os.Getenv("GITO_TEST_SECRET"))
	case "sleep":
		time.Sleep(time.Minute)
	case "flood":
		buf := make([]byte, 4096)
		for i := range buf {
			buf[i] = 'x'
		}
		for i := 0; i < 1024; i++ { // 4 MiB
			os.Stdout.Write(buf)
		}
	case "cwd":
		wd, _ := os.Getwd()
		fmt.Print(wd)
	case "exit":
		os.Exit(7)
	case "spawn":
		// start a grandchild that records its pid, then wait
		c := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
		c.Env = append(os.Environ(), "GITO_HELPER_MODE=sleep")
		_ = c.Start()
		fmt.Println(c.Process.Pid)
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func helperSpec(t *testing.T, mode string, extra ...string) Spec {
	t.Helper()
	args := append([]string{"-test.run=TestHelperProcess", "--"}, extra...)
	return Spec{
		Path: os.Args[0],
		Args: args,
		Dir:  t.TempDir(),
		Env:  []string{"GITO_HELPER_MODE=" + mode},
	}
}

func TestRunArgsVerbatim(t *testing.T) {
	want := []string{"$(touch x)", ";", "&&", "a b", "`id`"}
	spec := helperSpec(t, "args", want...)
	res, err := Run(context.Background(), spec, Options{})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("err=%v res=%+v out=%s", err, res, res.Output)
	}
	for _, w := range want {
		if !strings.Contains(string(res.Output), "["+w+"]") {
			t.Errorf("missing %q in %q", w, res.Output)
		}
	}
	if _, err := os.Stat(filepath.Join(spec.Dir, "x")); err == nil {
		t.Error("shell interpolation happened")
	}
}

func TestRunParentEnvNotInherited(t *testing.T) {
	t.Setenv("GITO_TEST_SECRET", "hunter2")
	res, err := Run(context.Background(), helperSpec(t, "env"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(res.Output), "hunter2") || !strings.Contains(string(res.Output), `secret=""`) {
		t.Errorf("env leaked: %q", res.Output)
	}
}

func TestRunTimeout(t *testing.T) {
	start := time.Now()
	res, err := Run(context.Background(), helperSpec(t, "sleep"), Options{Timeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !res.TimedOut || res.Canceled {
		t.Errorf("want TimedOut only: %+v", res)
	}
	if time.Since(start) > 20*time.Second {
		t.Error("timeout did not kill child promptly")
	}
}

func TestRunCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	res, err := Run(ctx, helperSpec(t, "sleep"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Canceled || res.TimedOut {
		t.Errorf("want Canceled only: %+v", res)
	}
}

func TestRunOutputCap(t *testing.T) {
	res, err := Run(context.Background(), helperSpec(t, "flood"), Options{MaxOutput: 1024, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if res.TimedOut || res.ExitCode != 0 {
		t.Fatalf("child blocked or failed: %+v", res)
	}
	if !res.Truncated || len(res.Output) != 1024 {
		t.Errorf("truncated=%v len=%d", res.Truncated, len(res.Output))
	}
}

func TestRunCwd(t *testing.T) {
	spec := helperSpec(t, "cwd")
	res, err := Run(context.Background(), spec, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := filepath.EvalSymlinks(string(res.Output))
	want, _ := filepath.EvalSymlinks(spec.Dir)
	if got != want {
		t.Errorf("cwd = %q, want %q", got, want)
	}
}

func TestRunExitCode(t *testing.T) {
	res, err := Run(context.Background(), helperSpec(t, "exit"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 7 {
		t.Errorf("exit = %d", res.ExitCode)
	}
}

func TestRunStartFailure(t *testing.T) {
	_, err := Run(context.Background(), Spec{Path: filepath.Join(t.TempDir(), "nope")}, Options{})
	if err == nil {
		t.Error("want start error")
	}
}

func TestRunBusy(t *testing.T) {
	done := make(chan struct{})
	spec := helperSpec(t, "sleep")
	go func() {
		defer close(done)
		for {
			if _, err := Run(context.Background(), spec, Options{Timeout: 1500 * time.Millisecond}); err != ErrBusy {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, err := Run(context.Background(), helperSpec(t, "exit"), Options{})
		if err == ErrBusy {
			<-done
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("never observed ErrBusy")
	<-done
}

func TestRunKillsProcessGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process group pid probing is POSIX-only; Windows uses taskkill /T best effort")
	}
	res, err := Run(context.Background(), helperSpec(t, "spawn"), Options{Timeout: 700 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(string(res.Output)))
	if perr != nil {
		t.Fatalf("no grandchild pid in %q", res.Output)
	}
	p, _ := os.FindProcess(pid)
	for i := 0; i < 50; i++ {
		if p.Signal(syscallZero()) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("grandchild survived")
}
