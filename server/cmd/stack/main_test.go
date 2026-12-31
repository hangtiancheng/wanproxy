package main

import "testing"

func TestPorts(t *testing.T) {
	for _, key := range []string{"SERVER_PORT", "CLIENT_PORT", "MONITOR_PORT", "SSH_ECHO_PORT"} {
		t.Setenv(key, "")
	}
	for _, arg := range []string{"--server-port=0", "--client-port=65536", "--server-port=5173", "--monitor-port=8311", "--ssh-echo-port=-1"} {
		if _, err := parseOptions([]string{arg}); err == nil {
			t.Fatal(arg)
		}
	}
	if opts, err := parseOptions([]string{"--server-port", "3201"}); err != nil || opts.serverPort != 3201 {
		t.Fatal(opts, err)
	}
}
