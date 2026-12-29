package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestStartGate(t *testing.T) {
	id := fmt.Sprintf("split-sink-test-%d", os.Getpid())
	leave, err := enterStart(id)
	if err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		leave, err := enterStart(id)
		if err == nil {
			leave()
		}
		second <- err
	}()
	select {
	case err := <-second:
		t.Fatalf("two at once: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	leave()
	select {
	case err := <-second:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the second never got in")
	}
}
