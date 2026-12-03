package safety

import "testing"

func TestCheckAutoAbortThresholds(t *testing.T) {
	tests := []struct {
		status HostStatus
		swap   uint64
		ok     bool
	}{
		{HostStatus{CPUPercent: 84, RAMPercent: 79, SwapUsedKB: 100}, 100, true},
		{HostStatus{CPUPercent: 86, RAMPercent: 50, SwapUsedKB: 100}, 100, false},
		{HostStatus{CPUPercent: 50, RAMPercent: 81, SwapUsedKB: 100}, 100, false},
		{HostStatus{CPUPercent: 50, RAMPercent: 50, SwapUsedKB: 101}, 100, false},
	}

	for i, test := range tests {
		err := Check(test.status, test.swap)
		if (err == nil) != test.ok {
			t.Fatalf("case %d: error = %v, want ok=%v", i, err, test.ok)
		}
	}
}

func TestCheckHonorsLowTemporaryThreshold(t *testing.T) {
	err := CheckWithThresholds(HostStatus{CPUPercent: 1, RAMPercent: 10}, 0, 0.1, 80, true)
	if err == nil {
		t.Fatal("low CPU threshold did not trigger abort")
	}
}
