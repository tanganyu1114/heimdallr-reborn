package probe

import (
	"strings"
	"testing"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

// TestGateRejectsAProbeInsideTheMinimumInterval verifies the interval is
// counted per target and that the rejection carries the remaining delay.
func TestGateRejectsAProbeInsideTheMinimumInterval(t *testing.T) {
	clock := newFakeClock()
	gate := newGate(&GateSettings{MinInterval: 5 * time.Second}, clock.Now)
	target := testTarget()

	release, err := gate.Acquire(target)
	if err != nil {
		t.Fatalf("the first probe was rejected: %v", err)
	}
	release()

	clock.Advance(2 * time.Second)
	_, err = gate.Acquire(target)
	if !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("the repeated probe was not throttled: %v", err)
	}
	delay, ok := retryDelay(err)
	if !ok || delay != 3*time.Second {
		t.Fatalf("the rejection promised %v (carried: %t), want 3s", delay, ok)
	}
	if !strings.Contains(failureChain(err), "retry in 3s") {
		t.Fatalf("the rejection does not tell the caller when to retry: %s", failureChain(err))
	}

	other := Target("other.example.com", "nginx.conf", nil)
	if _, err := gate.Acquire(other); err != nil {
		t.Fatalf("a probe of another target was rejected: %v", err)
	}

	clock.Advance(3 * time.Second)
	if _, err := gate.Acquire(target); err != nil {
		t.Fatalf("the probe after the interval was rejected: %v", err)
	}
}

// TestGateBoundsTheConcurrentProbes verifies the ceiling on the probes running
// at the same time.
func TestGateBoundsTheConcurrentProbes(t *testing.T) {
	clock := newFakeClock()
	gate := newGate(&GateSettings{MaxConcurrent: 1}, clock.Now)

	release, err := gate.Acquire(testTarget())
	if err != nil {
		t.Fatalf("the first probe was rejected: %v", err)
	}

	_, err = gate.Acquire(Target("other.example.com", "nginx.conf", nil))
	if !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("the probe above the ceiling was not throttled: %v", err)
	}
	// Without a minimum interval there is no delay to promise: the failure
	// must not publish a zero retry-after that reads as "ask again now".
	if delay, ok := retryDelay(err); ok {
		t.Fatalf("the rejection promised a retry delay of %v with no interval configured", delay)
	}
	chain := failureChain(err)
	if strings.Contains(chain, "retry in") {
		t.Fatalf("the rejection promises a delay it cannot know: %s", chain)
	}
	if !strings.Contains(chain, "retry once a running probe finished") {
		t.Fatalf("the rejection does not explain how to retry: %s", chain)
	}

	release()
	second, err := gate.Acquire(Target("other.example.com", "nginx.conf", nil))
	if err != nil {
		t.Fatalf("the probe after a release was rejected: %v", err)
	}
	second()
}

// TestGateWithoutLimitsNeverRefuses verifies the zero and negative settings:
// zero means unbounded, and a negative value is clamped instead of refusing
// every probe.
func TestGateWithoutLimitsNeverRefuses(t *testing.T) {
	cases := []struct {
		name     string
		settings GateSettings
	}{
		{name: "zero means unbounded", settings: GateSettings{}},
		{name: "negative values are clamped", settings: GateSettings{
			MinInterval:   -time.Second,
			MaxConcurrent: -1,
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gate := newGate(&testCase.settings, newFakeClock().Now)
			releases := make([]func(), 0, 3)
			for i := 0; i < 3; i++ {
				release, err := gate.Acquire(testTarget())
				if err != nil {
					t.Fatalf("probe %d was rejected: %v", i, err)
				}
				releases = append(releases, release)
			}
			for _, release := range releases {
				release()
			}
		})
	}
}

// TestGateReleasesAnAcquiredSlotOnce verifies a double release does not hand
// the same slot back twice.
func TestGateReleasesAnAcquiredSlotOnce(t *testing.T) {
	gate := newGate(&GateSettings{MaxConcurrent: 1}, newFakeClock().Now)
	release, err := gate.Acquire(testTarget())
	if err != nil {
		t.Fatalf("the first probe was rejected: %v", err)
	}
	release()
	release()

	if _, err := gate.Acquire(testTarget()); err != nil {
		t.Fatalf("the slot was not released: %v", err)
	}
}
