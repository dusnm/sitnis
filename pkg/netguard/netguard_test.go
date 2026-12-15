package netguard

import (
	"errors"
	"testing"
)

func TestRefusePrivate(t *testing.T) {
	for addr, ok := range map[string]bool{
		"93.184.215.14:443": true, "[2606:2800:21f:cb07:6820:80da:af6b:8b2c]:443": true,
		"127.0.0.1:80": false, "10.0.0.1:80": false, "192.168.1.1:80": false, "172.16.0.1:80": false,
		"169.254.169.254:80": false, "100.64.0.1:80": false, "0.0.0.0:80": false, "[::1]:80": false,
		"[fe80::1]:80": false, "[fd00::1]:80": false, "[::ffff:127.0.0.1]:80": false, "224.0.0.1:80": false,
		"example.com:80": false,
	} {
		err := RefusePrivate("tcp", addr, nil)
		if (err == nil) != ok || (err != nil && !errors.Is(err, ErrPrivate)) {
			t.Errorf("%s: %v", addr, err)
		}
	}
}
