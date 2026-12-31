package organizer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"joycurator/internal/infra/fsops"
	"joycurator/internal/matching"
	"joycurator/internal/model"
	"joycurator/internal/trace"
)

type cancelAfterPartialCopy struct {
	context.Context
	op     *Operation
	cancel context.CancelFunc
}

func (c cancelAfterPartialCopy) Err() error {
	if c.op.Temp != "" {
		if info, err := os.Stat(c.op.Temp); err == nil && info.Size() > 0 {
			c.cancel()
		}
	}
	return c.Context.Err()
}

func TestCancelPartialCopyKeepsSourceAndRemovesStaging(t *testing.T) {
	for _, mode := range []string{"copy", "move"} {
		t.Run(mode, func(t *testing.T) {
			e, op, _ := fixture(t, mode)
			if mode == "move" {
				e.FS.DeviceOf = func(os.FileInfo) uint64 { return ^uint64(0) }
			}
			body := bytes.Repeat([]byte("video"), 2<<20)
			if err := os.WriteFile(op.Source, body, 0644); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(op.Source)
			if err != nil {
				t.Fatal(err)
			}
			op.Size, op.MTime = info.Size(), info.ModTime().UnixNano()
			base, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := cancelAfterPartialCopy{base, op, cancel}
			err = e.Run(ctx, op, func() error { return nil })
			if !errors.Is(err, context.Canceled) || op.Status != "pending" || op.Temp != "" {
				t.Fatal("partial copy was not cleaned up", op.Status, op.Temp, err)
			}
			requireMeasured(t, op, 0)
			if got, err := os.ReadFile(op.Source); err != nil || !bytes.Equal(got, body) {
				t.Fatal("cancelled copy changed source", err)
			}
			if _, err := os.Stat(op.Target); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("cancelled copy published target", err)
			}
			staged, err := filepath.Glob(filepath.Join(filepath.Dir(op.Target), ".joycurator-*"))
			if err != nil || len(staged) != 0 {
				t.Fatal("cancelled copy left temporary files", staged, err)
			}
		})
	}
}

func fixture(t *testing.T, mode string) (*Engine, *Operation, []byte) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows execution unsupported")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mkv")
	body := []byte("media bytes for verification")
	if err := os.WriteFile(source, body, 0644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	access, err := fsops.New([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{FS: access}, &Operation{ID: 1, Source: source, Target: filepath.Join(dir, "organized", "target.mkv"), Mode: mode, Kind: "video", Size: info.Size(), MTime: info.ModTime().UnixNano(), Status: "pending"}, body
}
func TestModesAndUndo(t *testing.T) {
	for _, mode := range []string{"copy", "move", "hardlink"} {
		t.Run(mode, func(t *testing.T) {
			e, op, body := fixture(t, mode)
			save := func() error { return nil }
			if err := e.Run(context.Background(), op, save); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(op.Target)
			if err != nil || string(got) != string(body) {
				t.Fatal("incorrect target", err)
			}
			if mode == "move" {
				if _, err = os.Stat(op.Source); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("move retained source")
				}
			}
			if mode == "hardlink" {
				src, _ := os.Stat(op.Source)
				dst, _ := os.Stat(op.Target)
				if !os.SameFile(src, dst) {
					t.Fatal("not a hardlink")
				}
			}
			if err = e.Undo(context.Background(), op, save); err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(op.Target); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("undo retained target")
			}
			got, err = os.ReadFile(op.Source)
			if err != nil || string(got) != string(body) {
				t.Fatal("source not restored", err)
			}
		})
	}
}

func TestOrganizeCleansEmptySourceDirectories(t *testing.T) {
	for _, tc := range []struct {
		name        string
		mode        string
		kind        string
		crossDevice bool
		remaining   string
	}{
		{name: "move", mode: "move", kind: "video"},
		{name: "cross-device move", mode: "move", kind: "video", crossDevice: true},
		{name: "subtitle move", mode: "move", kind: "subtitle"},
		{name: "nonempty source", mode: "move", kind: "video", remaining: "release/disc/notes.txt"},
		{name: "nonempty ancestor", mode: "move", kind: "video", remaining: "release/notes.txt"},
		{name: "copy", mode: "copy", kind: "video"},
		{name: "hardlink", mode: "hardlink", kind: "video"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, op, body := fixture(t, tc.mode)
			root := filepath.Dir(op.Source)
			boundary := filepath.Join(root, "inbox")
			parent := filepath.Join(boundary, "release")
			dir := filepath.Join(parent, "disc")
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(op.Source, filepath.Join(dir, "source.mkv")); err != nil {
				t.Fatal(err)
			}
			op.Source, op.Kind = filepath.Join(dir, "source.mkv"), tc.kind
			if tc.crossDevice {
				e.FS.DeviceOf = func(os.FileInfo) uint64 { return ^uint64(0) }
			}
			if tc.remaining != "" {
				if err := os.WriteFile(filepath.Join(boundary, tc.remaining), []byte("keep"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			run := Run{ID: "cleanup", Purpose: "organize", Ops: []Work{{Operation: *op}}}
			store := &memoryRuns{items: map[string]Run{run.ID: run}}
			service := &Service{access: e.FS, coordinator: NewCoordinator(), store: store,
				settings: fixedSettings{model.Settings{SourceRoot: boundary}},
				factory:  func(model.Settings, *trace.Recorder) (matching.Provider, error) { return noCatalog{}, nil },
				runner:   func(func(context.Context, string) ([]byte, error)) Runner { return e },
			}
			if result := service.work(context.Background(), run); result.State != "completed" {
				t.Fatal(result.Error)
			}
			completed, err := store.Run(run.ID)
			if err != nil {
				t.Fatal(err)
			}
			*op = completed.Ops[0].Operation
			for path, removed := range map[string]bool{
				dir:    tc.mode == "move" && tc.remaining != "release/disc/notes.txt",
				parent: tc.mode == "move" && tc.remaining == "",
			} {
				_, err := os.Stat(path)
				if removed && !errors.Is(err, os.ErrNotExist) || !removed && err != nil {
					t.Fatalf("directory %s: removed=%v, err=%v", path, removed, err)
				}
			}
			if _, err := os.Stat(boundary); err != nil {
				t.Fatal("cleanup removed configured source root", err)
			}
			if tc.remaining != "" {
				if got, err := os.ReadFile(filepath.Join(boundary, tc.remaining)); err != nil || string(got) != "keep" {
					t.Fatal("remaining file changed", err)
				}
			}
			if err := e.Undo(context.Background(), op, func() error { return nil }); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(op.Source); err != nil || !bytes.Equal(got, body) {
				t.Fatal("undo did not restore source", err)
			}
		})
	}
}

func TestNoOverwriteAndExternalChange(t *testing.T) {
	e, op, _ := fixture(t, "copy")
	if err := os.MkdirAll(filepath.Dir(op.Target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(op.Target, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background(), op, func() error { return nil }); err == nil {
		t.Fatal("overwrote existing file")
	}
	got, _ := os.ReadFile(op.Target)
	if string(got) != "existing" {
		t.Fatal("existing data changed")
	}
	e, op, _ = fixture(t, "copy")
	if err := e.Run(context.Background(), op, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(op.Target, []byte("external change"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := e.Undo(context.Background(), op, func() error { return nil }); err == nil {
		t.Fatal("undo accepted changed target")
	}
	if got, err := os.ReadFile(op.Target); err != nil || string(got) != "external change" {
		t.Fatal("external file changed", err)
	}
}
func TestInterruptedPublicationNeedsManualReview(t *testing.T) {
	e, op, _ := fixture(t, "move")
	crash := errors.New("simulated crash")
	if err := e.Run(context.Background(), op, func() error {
		if op.Status == "published" {
			return crash
		}
		return nil
	}); !errors.Is(err, crash) {
		t.Fatal(err)
	}
	if err := e.Run(context.Background(), op, func() error { return nil }); !errors.Is(err, errManualReview) {
		t.Fatal("unexpected recovery", err)
	}
	if _, err := os.Stat(op.Source); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("direct rename did not remove source")
	}
}
func TestAuthorizedRoots(t *testing.T) {
	e, op, _ := fixture(t, "copy")
	outside := filepath.Join(t.TempDir(), "escaped")
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(filepath.Dir(op.Source), "link")); err != nil {
		t.Fatal(err)
	}
	op.Target = filepath.Join(filepath.Dir(op.Source), "link", "escaped")
	if err := e.Run(context.Background(), op, func() error { return nil }); err == nil {
		t.Fatal("escaped authorized root")
	}
	if _, err := os.Stat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote outside root")
	}
}

func TestFastPathRejectsSymlinkTarget(t *testing.T) {
	e, op, _ := fixture(t, "copy")
	if err := os.MkdirAll(filepath.Dir(op.Target), 0755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(op.Source), "other.mkv")
	if err := os.WriteFile(outside, []byte("unchanged"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, op.Target); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background(), op, func() error { return nil }); err == nil {
		t.Fatal("symlink target accepted")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "unchanged" {
		t.Fatal("symlink destination changed", err)
	}
}

// stopAfterPublish halts a run right after the target is published, so the
// source file still exists and both sides can be compared.
func stopAfterPublish(t *testing.T, e *Engine, op *Operation) {
	t.Helper()
	stop := errors.New("stop after publish")
	if err := e.Run(context.Background(), op, func() error {
		if op.Status == "published" {
			return stop
		}
		return nil
	}); !errors.Is(err, stop) {
		t.Fatalf("run did not stop after publish: %v", err)
	}
}

func TestSameDeviceMoveRenames(t *testing.T) {
	e, op, _ := fixture(t, "move")
	stopAfterPublish(t, e, op)
	if _, err := os.Stat(op.Source); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("same-device move retained source")
	}
	if op.Temp != "" {
		t.Fatal("same-device move created a temporary copy")
	}
}

func TestCrossDeviceMoveCopiesBeforeRemovingSource(t *testing.T) {
	e, op, body := fixture(t, "move")
	// Pretend the target lives on another filesystem.
	e.FS.DeviceOf = func(os.FileInfo) uint64 { return ^uint64(0) }
	stopAfterPublish(t, e, op)
	source, err := os.Stat(op.Source)
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Stat(op.Target)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(source, target) {
		t.Fatal("cross-device move staged through a link instead of copying")
	}
	if err = e.Run(context.Background(), op, func() error { return nil }); !errors.Is(err, errManualReview) {
		t.Fatal("unexpected automatic recovery", err)
	}
	if _, err = os.Stat(op.Source); err != nil {
		t.Fatal("source removed before publication was journaled", err)
	}
	got, err := os.ReadFile(op.Target)
	if err != nil || string(got) != string(body) {
		t.Fatal("target content wrong", err)
	}
}

func TestCrossDeviceMoveAndPathUndo(t *testing.T) {
	e, op, body := fixture(t, "move")
	e.FS.DeviceOf = func(os.FileInfo) uint64 { return ^uint64(0) }
	save := func() error { return nil }
	if err := e.Run(context.Background(), op, save); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(op.Source); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("source remained after cross-device move")
	}
	if err := e.Undo(context.Background(), op, save); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(op.Source)
	if err != nil || string(got) != string(body) {
		t.Fatal("cross-device undo did not restore source", err)
	}
	if _, err := os.Stat(op.Target); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cross-device undo retained target")
	}
}

func TestOverwriteAndCancel(t *testing.T) {
	e, op, body := fixture(t, "copy")
	if err := os.MkdirAll(filepath.Dir(op.Target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(op.Target, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Stat(op.Target)
	op.Replace, op.ReplaceIdentity, op.ReplaceSize, op.ReplaceMTime = true, fsops.Identity(old), old.Size(), old.ModTime().UnixNano()
	if err := e.Run(context.Background(), op, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(op.Target)
	if err != nil || string(got) != string(body) {
		t.Fatal("overwrite failed", err)
	}
	if op.ReplaceHold != "" {
		t.Fatal("old file hold not cleaned")
	}
	if err := e.Undo(context.Background(), op, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(op.Target); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("old file unexpectedly restored")
	}

	e, op, _ = fixture(t, "copy")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = e.Run(ctx, op, func() error {
		if op.Status == "preparing" {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || op.Status != "pending" {
		t.Fatal("cancel did not clean owned temporary file", err, op.Status)
	}
	if _, err := os.Stat(op.Target); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancel published target")
	}
}
