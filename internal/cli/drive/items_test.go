package drive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roman-16/proton-cli/internal/localfile"
	drivesvc "github.com/roman-16/proton-cli/internal/service/drive"
)

func TestAListingNamesAFileByWhereItIs(t *testing.T) {
	row := drivesvc.Child{Name: "scratch.tmp", Path: "/Build/obj/scratch.tmp"}
	if got := nameCell(t, true)(row); got != "/Build/obj/scratch.tmp" {
		t.Errorf("a row from across the tree is %q, want the path it sits at", got)
	}
	if got := nameCell(t, false)(row); got != "scratch.tmp" {
		t.Errorf("a row of one folder's children is %q, want the name alone", got)
	}
}

func nameCell(t *testing.T, paths bool) func(drivesvc.Child) string {
	t.Helper()
	for _, column := range childColumns(paths) {
		if column.Header == "NAME" {
			return column.Cell
		}
	}
	t.Fatal("a listing of items has no NAME column")
	return func(drivesvc.Child) string { return "" }
}

func TestAFolderDownloadSortsWhatIsAlreadyThere(t *testing.T) {
	top := filepath.Join(t.TempDir(), "Documents")
	when := time.Date(2026, 3, 12, 9, 41, 0, 0, time.UTC)
	if err := localfile.Publish(filepath.Join(top, "held.txt"), []byte("held"), when); err != nil {
		t.Fatal(err)
	}
	files := []drivesvc.PlannedFile{
		{Path: "/held.txt", Plain: 4, Modified: when},
		{Path: "/sub/new.txt", Plain: 3, Modified: when},
	}
	plan := &drivesvc.DownloadPlan{Folders: []string{"/sub"}, Files: files}
	owed, held, err := sortTree(top, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if held != 1 || len(owed) != 1 || owed[0].Path != "/sub/new.txt" {
		t.Errorf("held %d, owed %+v; want the file already there kept and the new one owed", held, owed)
	}

	if err := os.WriteFile(filepath.Join(top, "held.txt"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = sortTree(top, plan, false)
	if err == nil || !strings.Contains(err.Error(), "held.txt") || !strings.Contains(err.Error(), "differ") {
		t.Errorf("a file that differs = %v, want a refusal naming it", err)
	}
	owed, held, err = sortTree(top, plan, true)
	if err != nil || held != 0 || len(owed) != 2 {
		t.Errorf("--force owes %d and keeps %d (%v), want everything downloaded again", len(owed), held, err)
	}
}

func TestDownloadTreeRefusesConflictingNames(t *testing.T) {
	for _, plan := range []*drivesvc.DownloadPlan{
		{Folders: []string{"/a?b", "/a:b"}},
		{Folders: []string{"/a?b"}, Files: []drivesvc.PlannedFile{{Path: "/a:b"}}},
		{Files: []drivesvc.PlannedFile{{Path: "/missing/parent"}}},
	} {
		if _, _, err := sortTree(t.TempDir(), plan, true); err == nil {
			t.Errorf("ambiguous path in %+v", plan)
		}
	}
	for _, force := range []bool{false, true} {
		top := t.TempDir()
		files := []drivesvc.PlannedFile{{Path: "/note:1"}, {Path: "/note?1"}}
		if _, _, err := sortTree(top, &drivesvc.DownloadPlan{Files: files}, force); err == nil {
			t.Errorf("colliding files accepted with force=%v", force)
		}
	}
}

func TestDownloadTreeRefusesRedirectedFolder(t *testing.T) {
	top := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(top, "linked")); err != nil {
		t.Skip(err)
	}
	files := []drivesvc.PlannedFile{{Path: "/linked/note"}}
	if _, _, err := sortTree(top, &drivesvc.DownloadPlan{Folders: []string{"/linked"}, Files: files}, true); err == nil {
		t.Error("redirected folder accepted")
	}
}
