package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Entry is one row of the vault index.
type Entry struct{ Name, Desc string }

// Backend shells out to the vault CLI. It holds no crypto and never
// touches ~/.vault files directly.
type Backend struct{ bin string }

func NewBackend() *Backend {
	bin := os.Getenv("VAULT_BIN")
	if bin == "" {
		bin = "vault"
	}
	return &Backend{bin: bin}
}

func (b *Backend) run(stdin string, args ...string) (string, error) {
	cmd := exec.Command(b.bin, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return stdout.String(), nil
}

func (b *Backend) List() ([]Entry, error) {
	out, err := b.run("", "list")
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		name, desc, _ := strings.Cut(line, "\t")
		entries = append(entries, Entry{Name: name, Desc: desc})
	}
	return entries, nil
}

func (b *Backend) Get(name string) (string, error) {
	out, err := b.run("", "get", name)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\n"), nil
}

// withBodyFile writes body to a private temp file for the CLI's
// --body-file flag and removes it afterwards.
func (b *Backend) withBodyFile(body string, fn func(path string) error) error {
	f, err := os.CreateTemp("", "vault-tui-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return fn(f.Name())
}

func (b *Backend) Add(name, desc, body string) error {
	return b.withBodyFile(body, func(p string) error {
		_, err := b.run("", "add", name, "--desc", desc, "--body-file", p)
		return err
	})
}

func (b *Backend) Edit(name, desc, body string) error {
	return b.withBodyFile(body, func(p string) error {
		args := []string{"edit", name, "--body-file", p}
		if desc != "" {
			args = append(args, "--desc", desc)
		}
		_, err := b.run("", args...)
		return err
	})
}

func (b *Backend) Rename(old, new string) error {
	_, err := b.run("", "rename", old, new)
	return err
}

func (b *Backend) Remove(name string) error {
	_, err := b.run("y\n", "remove", name)
	return err
}
