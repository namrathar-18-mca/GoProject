package unit5

import (
	"reflect"
	"testing"
	"time"
)

func TestConcurrentSquares(t *testing.T) {
	got := ConcurrentSquares([]int{1, 2, 3, 4})
	want := []int{1, 4, 9, 16}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ConcurrentSquares() = %v, want %v", got, want)
	}
}

func TestCounters(t *testing.T) {
	want := 1000
	gotMutex := CountWithMutex(10, 100)
	if gotMutex != want {
		t.Fatalf("CountWithMutex() = %d, want %d", gotMutex, want)
	}

	gotAtomic := CountWithAtomic(10, 100)
	if gotAtomic != int64(want) {
		t.Fatalf("CountWithAtomic() = %d, want %d", gotAtomic, want)
	}
}

func TestDirectionalChannelsPipeline(t *testing.T) {
	in := GenerateNumbers(4)
	out := DoubleNumbers(in)
	got := Collect(out)
	want := []int{2, 4, 6, 8}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pipeline output = %v, want %v", got, want)
	}
}

func TestFirstResultSelect(t *testing.T) {
	v, err := FirstResult(200*time.Millisecond,
		func() int {
			time.Sleep(20 * time.Millisecond)
			return 10
		},
		func() int {
			time.Sleep(80 * time.Millisecond)
			return 20
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v != 10 {
		t.Fatalf("expected first value 10, got %d", v)
	}
}

func BenchmarkCountWithAtomic(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = CountWithAtomic(8, 250)
	}
}
