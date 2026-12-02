package repository

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPgDumperRestoreRejectsUnsafeSQLWithoutDeadlock(t *testing.T) {
	dumper, _ := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		// Exits immediately without reading stdin to also verify no pipe deadlock.
		return pgDumperHelperCommand(ctx, "failure")
	})

	// Safe SQL + child exits early => must report child failure without hanging.
	err := dumper.Restore(context.Background(), strings.NewReader("SELECT 1;\n"))
	require.Error(t, err)
	require.NotContains(t, err.Error(), "unsafe backup SQL")

	// Unsafe SQL => must reject with unsafe backup SQL.
	dumper2, _ := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return pgDumperHelperCommand(ctx, "empty")
	})
	err = dumper2.Restore(context.Background(), strings.NewReader("SELECT 1; \\! id\n"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsafe backup SQL")
}

// This helper records actual child-process stdin events. It does not emulate
// PostgreSQL transactions; the EOF marker proves pipe shutdown ordering only.
func TestPgDumperRestoreHelperProcess(t *testing.T) {
	if os.Getenv("SUB2API_RESTORE_TEST_HELPER") != "stdin" {
		return
	}
	reader := bufio.NewReader(os.Stdin)
	first, err := reader.ReadString('\n')
	if err != nil {
		os.Exit(2)
	}
	prefixMarker := os.Getenv("SUB2API_RESTORE_PREFIX_MARKER")
	if err := os.WriteFile(prefixMarker+".tmp", []byte(first), 0o600); err != nil {
		os.Exit(3)
	}
	// Publish readiness only after the complete prefix is written. The parent
	// can terminate this process as soon as it observes the marker.
	if err := os.Rename(prefixMarker+".tmp", prefixMarker); err != nil {
		os.Exit(3)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		os.Exit(4)
	}
	if err := os.WriteFile(os.Getenv("SUB2API_RESTORE_EOF_MARKER"), append([]byte(first), rest...), 0o600); err != nil {
		os.Exit(5)
	}
	os.Exit(0)
}

func restoreStdinHelperCommand(ctx context.Context, prefixMarker, eofMarker string) *exec.Cmd {
	executable, err := os.Executable()
	if err != nil {
		panic(err)
	}
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestPgDumperRestoreHelperProcess$")
	cmd.Env = append(os.Environ(),
		"SUB2API_RESTORE_TEST_HELPER=stdin",
		"SUB2API_RESTORE_PREFIX_MARKER="+prefixMarker,
		"SUB2API_RESTORE_EOF_MARKER="+eofMarker,
	)
	return cmd
}

func TestPgDumperRestoreStreamsValidSQLToChild(t *testing.T) {
	prefixMarker := filepath.Join(t.TempDir(), "prefix.txt")
	eofMarker := filepath.Join(t.TempDir(), "eof.txt")
	dumper, _ := newTestPgDumper(t, func(ctx context.Context, name string, args ...string) *exec.Cmd {
		require.Equal(t, "psql", name)
		require.Equal(t, []string{
			"-h", "db.example.test", "-p", "5432", "-U", "sub2api", "-d", "sub2api",
			"--no-psqlrc", "--single-transaction", "--set=ON_ERROR_STOP=1",
		}, args)
		return restoreStdinHelperCommand(ctx, prefixMarker, eofMarker)
	})
	sql := "SET standard_conforming_strings = on;\n" +
		"CREATE FUNCTION f() RETURNS text LANGUAGE sql AS $$ SELECT '\\!safe'; $$;\n" +
		"COPY public.set_config (id) FROM stdin;\n1\n\\.\n"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, dumper.Restore(ctx, strings.NewReader(sql)))
	contents, err := os.ReadFile(eofMarker)
	require.NoError(t, err)
	require.Equal(t, sql, string(contents), "valid SQL must reach child stdin intact and finish with EOF")
}

// Wait for the child to consume the safe prefix before releasing the rejected
// suffix, so rejection tests exercise a running child after a partial restore.
type restoreAfterPrefixReader struct {
	ctx    context.Context
	marker string
	suffix io.Reader
	ready  bool
}

func (r *restoreAfterPrefixReader) Read(p []byte) (int, error) {
	if !r.ready {
		timer := time.NewTicker(time.Millisecond)
		defer timer.Stop()
		for {
			if _, err := os.Stat(r.marker); err == nil {
				r.ready = true
				break
			} else if !errors.Is(err, os.ErrNotExist) {
				return 0, err
			}
			select {
			case <-r.ctx.Done():
				return 0, r.ctx.Err()
			case <-timer.C:
			}
		}
	}
	return r.suffix.Read(p)
}

type restoreFailReader struct{ err error }

func (r restoreFailReader) Read([]byte) (int, error) { return 0, r.err }

func TestPgDumperRestoreKillsChildBeforeEOFOnFailure(t *testing.T) {
	readFailure := errors.New("backup source read failed")
	cases := []struct {
		name   string
		suffix io.Reader
		want   string
	}{
		{"inline meta command", strings.NewReader("SELECT 2; \\! id\n"), "unsafe backup SQL"},
		{"EOF statement validation", strings.NewReader("DISCARD ALL\n"), "unsafe backup SQL"},
		{"read failure", restoreFailReader{readFailure}, "read backup SQL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prefixMarker := filepath.Join(t.TempDir(), "prefix.txt")
			eofMarker := filepath.Join(t.TempDir(), "eof.txt")
			dumper, _ := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
				return restoreStdinHelperCommand(ctx, prefixMarker, eofMarker)
			})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			input := io.MultiReader(strings.NewReader("SELECT 1;\n"), &restoreAfterPrefixReader{
				ctx: ctx, marker: prefixMarker, suffix: tc.suffix,
			})
			err := dumper.Restore(ctx, input)
			require.ErrorContains(t, err, tc.want)
			require.NoError(t, ctx.Err(), "restore must terminate without waiting for the context deadline")
			prefix, err := os.ReadFile(prefixMarker)
			require.NoError(t, err)
			require.Equal(t, "SELECT 1;\n", string(prefix), "child must have received the valid prefix")
			_, err = os.Stat(eofMarker)
			require.ErrorIs(t, err, os.ErrNotExist, "rejected input must kill the child before stdin reaches EOF")
		})
	}
}

func TestPgDumperRestoreReportsEarlyChildFailure(t *testing.T) {
	dumper, _ := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return pgDumperHelperCommand(ctx, "failure")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := dumper.Restore(ctx, strings.NewReader(strings.Repeat("SELECT 1;\n", 100000)))
	require.ErrorContains(t, err, "exit status 7")
	require.NotContains(t, err.Error(), "unsafe backup SQL")
	require.NoError(t, ctx.Err())
}

func TestPgDumperRestoreReportsSetupFailures(t *testing.T) {
	t.Run("stdin pipe", func(t *testing.T) {
		dumper, _ := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
			cmd := pgDumperHelperCommand(ctx, "empty")
			cmd.Stdin = strings.NewReader("")
			return cmd
		})
		require.ErrorContains(t, dumper.Restore(context.Background(), strings.NewReader("SELECT 1;\n")), "create psql stdin pipe")
	})
	t.Run("start", func(t *testing.T) {
		dumper, _ := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
			return exec.CommandContext(ctx, filepath.Join(t.TempDir(), "missing-psql"))
		})
		require.ErrorContains(t, dumper.Restore(context.Background(), strings.NewReader("SELECT 1;\n")), "start psql")
	})
}
