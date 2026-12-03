// Package transport implements permission-restricted Unix proxy transport.
package transport

import (
	"errors"
	"net"
	"os"
	"strconv"
)

// SystemdListener consumes exactly one inherited AF_UNIX listener (descriptor 3).
// It never creates an unprotected fallback listener if activation is missing.
func SystemdListener(path string) (net.Listener, error) {
	pid, err := strconv.Atoi(os.Getenv("LISTEN_PID"))
	if err != nil || pid != os.Getpid() || os.Getenv("LISTEN_FDS") != "1" {
		return nil, errors.New("Unix API requires one socket from systemd; start connect-server.socket and connect-server.service")
	}
	_ = os.Unsetenv("LISTEN_PID")
	_ = os.Unsetenv("LISTEN_FDS")
	_ = os.Unsetenv("LISTEN_FDNAMES")
	file := os.NewFile(3, "connect-server.socket")
	if file == nil {
		return nil, errors.New("systemd socket descriptor is unavailable")
	}
	defer file.Close()
	return unixListenerFromFile(file, path)
}

func unixListenerFromFile(file *os.File, path string) (net.Listener, error) {
	listener, err := net.FileListener(file)
	if err != nil {
		return nil, errors.New("systemd descriptor is not a listening socket")
	}
	addr, ok := listener.Addr().(*net.UnixAddr)
	if !ok || addr.Net != "unix" || addr.Name != path {
		_ = listener.Close()
		return nil, errors.New("systemd socket does not match the configured Unix API_LISTEN_ADDR")
	}
	return listener, nil
}
