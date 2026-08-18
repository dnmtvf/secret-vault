package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeVault writes a stub `vault` script to dir and returns its path.
func fakeVault(t *testing.T, dir string) string {
	t.Helper()
	script := `#!/usr/bin/env bash
set -euo pipefail
echo "$@" >> "$VAULT_FAKE_LOG"
case "${1:-}" in
  list) printf 'api\ttest api\nbetterstack\tbs creds\n' ;;
  get)  [ "${2:-}" = "api" ] && printf 'secret-body\n' || { echo "vault: no entry" >&2; exit 1; } ;;
  add)  shift; name="$1"; shift; while [ $# -gt 0 ]; do case "$1" in --body-file) shift; [ -s "$1" ] || { echo "vault: empty body" >&2; exit 1; } ;; esac; shift; done ;;
  edit) ;;
  rename) ;;
  remove) read -r c; [ "$c" = "y" ] || exit 1 ;;
esac
`
	path := filepath.Join(dir, "vault")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func newTestBackend(t *testing.T, dir string) *Backend {
	t.Helper()
	t.Setenv("VAULT_BIN", fakeVault(t, dir))
	t.Setenv("VAULT_FAKE_LOG", filepath.Join(dir, "calls.log"))
	return NewBackend()
}

func TestListParsesTSV(t *testing.T) {
	b := newTestBackend(t, t.TempDir())
	entries, err := b.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "api" || entries[1].Desc != "bs creds" {
		t.Fatalf("got %+v", entries)
	}
}

func TestGetReturnsBody(t *testing.T) {
	b := newTestBackend(t, t.TempDir())
	body, err := b.Get("api")
	if err != nil || body != "secret-body" {
		t.Fatalf("body=%q err=%v", body, err)
	}
}

func TestGetErrorCarriesStderr(t *testing.T) {
	b := newTestBackend(t, t.TempDir())
	_, err := b.Get("nope")
	if err == nil || !strings.Contains(err.Error(), "vault: no entry") {
		t.Fatalf("err=%v", err)
	}
}

func TestAddPassesBodyFile(t *testing.T) {
	dir := t.TempDir()
	b := newTestBackend(t, dir)
	if err := b.Add("x", "d", "the-body"); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	s := string(log)
	if !strings.Contains(s, "add x --desc d --body-file") {
		t.Fatalf("log=%q", s)
	}
}

func TestEditOmitsEmptyDesc(t *testing.T) {
	dir := t.TempDir()
	b := newTestBackend(t, dir)
	if err := b.Edit("x", "", "body"); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	if strings.Contains(string(log), "--desc") {
		t.Fatalf("log=%q", log)
	}
}

func TestRenamePassesArgs(t *testing.T) {
	dir := t.TempDir()
	b := newTestBackend(t, dir)
	if err := b.Rename("old", "new"); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
	if !strings.Contains(string(log), "rename old new") {
		t.Fatalf("log=%q", log)
	}
}

func TestRemoveConfirms(t *testing.T) {
	b := newTestBackend(t, t.TempDir())
	if err := b.Remove("api"); err != nil {
		t.Fatal(err)
	}
}
