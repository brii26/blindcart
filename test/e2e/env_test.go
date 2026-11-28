//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type Env struct {
	ServerURL, ClientURL, DBPath, KeysDir string
	root, dir, profile                    string
	server, client                        *process
}

type process struct {
	cmd  *exec.Cmd
	done chan error
	log  bytes.Buffer
}

var buildOnce sync.Once
var buildErr error

func StartEnv(t *testing.T, profile string) *Env {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	buildOnce.Do(func() {
		cmd := exec.Command("go", "build", "-o", "bin/", "./cmd/server", "./cmd/client")
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("build binaries: %w: %s", err, output)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	dir := t.TempDir()
	e := &Env{root: root, dir: dir, profile: profile, DBPath: filepath.Join(dir, "accounts.db"), KeysDir: filepath.Join(dir, "keys")}
	if err := os.MkdirAll(e.KeysDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Stop)
	e.RestartServer(t)
	e.RestartClient(t)
	return e
}

func (e *Env) start(t *testing.T, binary, addrKey string) (*process, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	p := &process{done: make(chan error, 1)}
	p.cmd = exec.Command(filepath.Join(e.root, "bin", binary))
	p.cmd.Dir = e.dir
	// Inherit toolchain settings, but keep the child configuration isolated from the developer's environment.
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "BLINDCART_") {
			p.cmd.Env = append(p.cmd.Env, variable)
		}
	}
	p.cmd.Env = append(p.cmd.Env,
		addrKey+"="+addr,
		"BLINDCART_DB="+e.DBPath,
		"BLINDCART_KEYS_DIR="+e.KeysDir,
		"BLINDCART_SERVER_URL="+e.ServerURL,
		"BLINDCART_PROFILES_FILE="+filepath.Join(e.root, "config", "profiles.yaml"),
		"BLINDCART_PROFILE="+e.profile,
		"BLINDCART_CATALOG="+filepath.Join(e.root, "data", "catalog.json"),
		"BLINDCART_DISCOUNTS="+filepath.Join(e.root, "data", "discounts.json"))
	p.cmd.Stdout, p.cmd.Stderr = &p.log, &p.log
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.stop)
	go func() { p.done <- p.cmd.Wait() }()
	url := "http://" + addr
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-p.done:
			p.done <- err
			t.Fatalf("%s exited during startup: %v\n%s", binary, err, p.log.String())
		default:
		}
		res, err := client.Get(url + "/healthz")
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return p, url
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	p.stop()
	t.Fatalf("%s did not become healthy\n%s", binary, p.log.String())
	return nil, ""
}

func (p *process) stop() {
	if p == nil || p.cmd == nil {
		return
	}
	select {
	case err := <-p.done:
		p.done <- err
		return
	default:
	}
	_ = p.cmd.Process.Signal(os.Interrupt)
	select {
	case err := <-p.done:
		p.done <- err
	case <-time.After(3 * time.Second):
		_ = p.cmd.Process.Kill()
		err := <-p.done
		p.done <- err
	}
}

func (e *Env) RestartServer(t *testing.T) {
	t.Helper()
	e.server.stop()
	e.server, e.ServerURL = e.start(t, "server", "BLINDCART_SERVER_ADDR")
}

func (e *Env) RestartClient(t *testing.T) {
	t.Helper()
	e.client.stop()
	e.client, e.ClientURL = e.start(t, "client", "BLINDCART_CLIENT_ADDR")
}

func (e *Env) Stop() {
	e.client.stop()
	e.server.stop()
}

// LoadFixture reads only a named artifact from a fixture directory under test/fixtures/keys.
func (e *Env) LoadFixture(t *testing.T, name string) []byte {
	t.Helper()
	if !filepath.IsLocal(name) {
		t.Fatal("fixture name must be a local relative path")
	}
	data, err := os.ReadFile(filepath.Join(e.root, "test", "fixtures", "keys", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
