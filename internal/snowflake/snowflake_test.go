package snowflake

import (
	"strconv"
	"testing"
	"time"
)

func TestNextIsMonotonicAndUnique(t *testing.T) {
	g := New()
	base := time.UnixMilli(1767225600000) // 2026-01-01T00:00:00Z
	var prev uint64
	for i := 0; i < 5000; i++ {
		id := g.NextAt(base.Add(time.Duration(i/10) * time.Millisecond))
		n, err := strconv.ParseUint(id, 10, 64)
		if err != nil {
			t.Fatalf("id %q is not numeric: %v", id, err)
		}
		if n <= prev {
			t.Fatalf("id is not monotonic: %d <= %d at %d", n, prev, i)
		}
		prev = n
	}
}

func TestNextAvoidsExistingIDRange(t *testing.T) {
	id := Next()
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	// 既存の noticord ID は 100000000000000000..999999999999999999 に収まる。
	if n >= 100000000000000000 && n < 1000000000000000000 {
		t.Fatalf("snowflake %d falls in the legacy random ID range", n)
	}
	ts, err := Time(id)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(ts) > time.Minute || time.Until(ts) > time.Minute {
		t.Fatalf("embedded time %v is not current", ts)
	}
}
