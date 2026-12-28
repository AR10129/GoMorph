package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
)

// fakeRedis is a server that, like Redis Enterprise and newer versions, accepts
// RESP3 and maintenance notifications. It answers every other command with OK.
func fakeRedis(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveFakeRedis(conn)
		}
	}()
	return listener.Addr().String()
}

func serveFakeRedis(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	readNumber := func() (int, error) {
		line, err := reader.ReadString('\n')
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(strings.TrimSpace(line[1:]))
	}
	for {
		count, err := readNumber()
		if err != nil {
			return
		}
		args := make([]string, count)
		for i := range args {
			size, err := readNumber()
			if err != nil {
				return
			}
			data := make([]byte, size+2)
			if _, err := io.ReadFull(reader, data); err != nil {
				return
			}
			args[i] = strings.ToLower(string(data[:size]))
		}
		reply := "+OK\r\n"
		switch args[0] {
		case "hello":
			reply = "%1\r\n$5\r\nproto\r\n:3\r\n"
		case "ping":
			reply = "+PONG\r\n"
		}
		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

// The second client used to be made from the first one's options, which made
// the server panic at startup when Redis supports maintenance notifications.
func TestRedisClientsWithMaintenanceNotifications(t *testing.T) {
	addr := fakeRedis(t)
	for _, url := range []string{addr, "redis://" + addr + "/0"} {
		client, err := newRedisClient(url, "")
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		if err := client.Ping(context.Background()).Err(); err != nil {
			t.Fatal(err)
		}
		waitingClient, err := newWaitingRedisClient(url, "")
		if err != nil {
			t.Fatal(err)
		}
		defer waitingClient.Close()
		if err := waitingClient.Ping(context.Background()).Err(); err != nil {
			t.Fatal(err)
		}
		if retries := waitingClient.Options().MaxRetries; retries != 0 {
			t.Errorf("waiting client retries %d times, want 0", retries)
		}
	}
}
