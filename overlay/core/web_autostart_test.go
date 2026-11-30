package core

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/listener"
	"github.com/metacubex/mihomo/tunnel"
)

func TestBootSavedCoreSequence(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "config.yaml"), []byte("mixed-port: 7890\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"", "init", "validate", "setup"} {
		t.Run("failure_"+failure, func(t *testing.T) {
			var calls []string
			run := func(name string) error {
				calls = append(calls, name)
				if failure == name {
					return errors.New("test rejection")
				}
				return nil
			}
			err := bootSavedCore(dataDir, savedCoreBootOps{
				init: func(params *InitParams) error {
					if params.HomeDir != dataDir || params.Version != 0 {
						t.Fatalf("unexpected init params: %+v", params)
					}
					return run("init")
				},
				validate: func(path string) error {
					if path != filepath.Join(dataDir, "config.yaml") {
						t.Fatalf("unexpected config path %q", path)
					}
					return run("validate")
				},
				setup: func(params *SetupParams) error {
					if params.Base != nil || len(params.SelectedMap) != 0 {
						t.Fatalf("unexpected setup params: %+v", params)
					}
					return run("setup")
				},
				start:    func() { calls = append(calls, "start") },
				shutdown: func() { calls = append(calls, "shutdown") },
			})
			want := map[string][]string{
				"":         {"init", "validate", "setup", "start"},
				"init":     {"init"},
				"validate": {"init", "validate", "shutdown"},
				"setup":    {"init", "validate", "setup", "shutdown"},
			}[failure]
			if !reflect.DeepEqual(calls, want) {
				t.Fatalf("calls = %v, want %v", calls, want)
			}
			if (err != nil) != (failure != "") {
				t.Fatalf("error = %v, injected failure %q", err, failure)
			}
		})
	}
}

func TestBootSavedCoreNeedsUsableConfig(t *testing.T) {
	for _, kind := range []string{"missing", "empty", "directory"} {
		t.Run(kind, func(t *testing.T) {
			dataDir := t.TempDir()
			configPath := filepath.Join(dataDir, "config.yaml")
			if kind == "empty" {
				if err := os.WriteFile(configPath, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			} else if kind == "directory" {
				if err := os.Mkdir(configPath, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			// Nil operations also prove no core function is called on this path.
			if err := bootSavedCore(dataDir, savedCoreBootOps{}); err == nil {
				t.Fatal("unusable config accepted")
			}
		})
	}
}

func TestSavedCoreAutostartDisabledByDefault(t *testing.T) {
	for _, value := range []string{"", "false", "0", "invalid"} {
		t.Setenv("FLCLASH_AUTO_START", value)
		startSavedCoreAtBoot()
	}
}

func TestCheckSavedCorePorts(t *testing.T) {
	configured := listener.Ports{MixedPort: 7890, SocksPort: 7891}
	for _, tt := range []struct {
		name       string
		configured listener.Ports
		active     listener.Ports
		checked    bool
		wantError  string
	}{
		{name: "all configured ports listening", configured: configured, active: configured, checked: true},
		{name: "mixed port unavailable", configured: configured, active: listener.Ports{SocksPort: 7891},
			wantError: "mixed-port 7890 is not listening"},
		{name: "wrong active port", configured: configured, active: listener.Ports{SocksPort: 7892, MixedPort: 7890},
			wantError: "socks-port 7891 is not listening"},
		{name: "no standard ports configured"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checked, err := checkSavedCorePorts(tt.configured, tt.active)
			if checked != tt.checked {
				t.Fatalf("checked = %v, want %v", checked, tt.checked)
			}
			if tt.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != tt.wantError {
				t.Fatalf("error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func TestSavedCoreMixedListenerProtocol(t *testing.T) {
	previousConfig, previousAllowLan := currentConfig, listener.AllowLan()
	listener.SetAllowLan(false)
	t.Cleanup(func() {
		currentConfig = previousConfig
		listener.SetAllowLan(previousAllowLan)
	})

	for _, protocol := range []string{"", "TCP", "UDP"} {
		t.Run(protocol, func(t *testing.T) {
			tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer tcp.Close()
			addr := tcp.Addr().(*net.TCPAddr)
			if protocol == "UDP" {
				udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: addr.IP, Port: addr.Port})
				if err != nil {
					t.Fatal(err)
				}
				defer udp.Close()
			}
			if protocol != "TCP" {
				_ = tcp.Close()
			}
			currentConfig = &config.Config{
				General: &config.General{Inbound: config.Inbound{MixedPort: addr.Port}},
			}
			listener.ReCreateMixed(addr.Port, tunnel.Tunnel)
			defer listener.ReCreateMixed(0, tunnel.Tunnel)

			checked, err := checkSavedCoreListeners()
			if protocol == "" {
				if !checked || err != nil {
					t.Fatalf("free port returned (%v, %v)", checked, err)
				}
				return
			}
			issue, ok := err.(*corePortIssue)
			if checked || !ok || issue.Port != addr.Port || issue.Protocol != protocol {
				t.Fatalf("occupied %s port returned (%v, %+v)", protocol, checked, err)
			}
		})
	}
}
