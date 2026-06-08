//go:build ignore

// prove_race.go demonstrates the logical race in TestServerSideXDS_InterceptorLeak_RDSUpdate.
//
// Run with: go run prove_race.go
//
// The race: inside updateUsableRouteConfiguration, new interceptors are
// counted (interceptorsCreated.Add) BEFORE applyConfiguration destroys the
// old ones (interceptorsDestroyed.Add). The main goroutine can observe
// interceptorsCreated==6 between those two steps.
//
// We reproduce it by inserting runtime.Gosched() at the exact race window,
// forcing the scheduler to switch to the polling goroutine at that moment.

package main

import (
	"fmt"
	"runtime"
	"sync/atomic"
)

// withoutFix mimics the broken loop: break as soon as created==6.
// Returns true if the assertion passed (destroyed==2 when created==6).
func withoutFix() bool {
	var created, destroyed atomic.Int32
	created.Store(2) // initial: 2 interceptors from rds1

	done := make(chan struct{})

	// Simulates the xDS callback goroutine processing the rds2 update.
	go func() {
		defer close(done)

		// fc1: build 2 new interceptors, destroy 1 old one.
		created.Add(1) // = 3
		created.Add(1) // = 4
		destroyed.Add(1) // = 1

		// fc2: build 2 new interceptors...
		created.Add(1) // = 5
		created.Add(1) // = 6  ← created hits 6 HERE

		// Yield at the exact race window — before destroying the old interceptor.
		// This lets the polling goroutine run and observe created==6 too early.
		runtime.Gosched()

		// ...then destroy the old one.
		destroyed.Add(1) // = 2
	}()

	// Simulates the broken test loop: break the moment created==6.
	for created.Load() != 6 {
		runtime.Gosched()
	}
	// Check destroyed immediately after seeing created==6.
	sawDestroyed := destroyed.Load()
	<-done
	return sawDestroyed == 2
}

// withFix mimics the fixed loop: only break when BOTH created==6 AND destroyed==2.
// Should always pass.
func withFix() bool {
	var created, destroyed atomic.Int32
	created.Store(2)

	done := make(chan struct{})

	go func() {
		defer close(done)

		created.Add(1) // = 3
		created.Add(1) // = 4
		destroyed.Add(1) // = 1

		created.Add(1) // = 5
		created.Add(1) // = 6

		runtime.Gosched() // same yield as above

		destroyed.Add(1) // = 2
	}()

	// Fixed loop: wait for BOTH conditions.
	for !(created.Load() == 6 && destroyed.Load() == 2) {
		runtime.Gosched()
	}
	sawDestroyed := destroyed.Load()
	<-done
	return sawDestroyed == 2
}

func main() {
	const runs = 100_000

	// --- WITHOUT FIX ---
	failures := 0
	for i := 0; i < runs; i++ {
		if !withoutFix() {
			failures++
		}
	}
	fmt.Printf("WITHOUT fix: %d/%d runs saw destroyed==1 when created==6 (RACE)\n", failures, runs)

	// --- WITH FIX ---
	failures = 0
	for i := 0; i < runs; i++ {
		if !withFix() {
			failures++
		}
	}
	fmt.Printf("WITH    fix: %d/%d runs saw destroyed==1 when created==6 (should be 0)\n", failures, runs)
}
