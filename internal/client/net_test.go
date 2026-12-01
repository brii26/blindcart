package client

import "testing"

func TestValidateLoopbackAddr(t *testing.T) {
	accepted := []string{
		"127.0.0.1:8081",
		"127.0.0.2:9000",
		"[::1]:8081",
		"localhost:8081",
		"LOCALHOST:8081",
	}
	for _, addr := range accepted {
		if err := ValidateLoopbackAddr(addr); err != nil {
			t.Errorf("ValidateLoopbackAddr(%q) unexpected error: %v", addr, err)
		}
	}

	rejected := []string{
		"",
		":8081",
		"0.0.0.0:8081",
		"[::]:8081",
		"192.168.1.5:8081",
		"10.0.0.1:8081",
		"example.com:8081",
		"127.0.0.1",
		"127.0.0.1:",
	}
	for _, addr := range rejected {
		if err := ValidateLoopbackAddr(addr); err == nil {
			t.Errorf("ValidateLoopbackAddr(%q) expected error, got nil", addr)
		}
	}
}
