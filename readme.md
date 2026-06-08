# grpc-go race proof

Proof for the race I found while fixing [grpc/grpc-go#9149](https://github.com/grpc/grpc-go/pull/9149).

## What's the race

In `updateUsableRouteConfiguration`, new interceptors are counted before old ones are destroyed:

```
fc2: created.Add(1) → 5
fc2: created.Add(1) → 6   ← test loop breaks here
fc2: destroyed.Add(1) → 2  ← this hasn't run yet
```

The test was breaking as soon as `interceptorsCreated == 6` but `interceptorsDestroyed` hadn't reached 2 yet. Two independent atomics, no ordering guarantee between them. Doesn't show up with `-race` since both are accessed atomically.

## Run it

```bash
go run prove_race.go
```

Output:

```
WITHOUT fix:  99487/100000 runs saw destroyed==1 when created==6 (RACE)
WITH    fix:      0/100000 runs saw destroyed==1 when created==6 (should be 0)
```

`runtime.Gosched()` is inserted at the exact race window to force the scheduler to switch at that moment, making the race deterministic. On a real machine the window is microseconds wide which is why it only shows up in CI.
