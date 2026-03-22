package unit3

import "testing"

func TestUnfurlAndSum_Table(t *testing.T) {
	tests := []struct {
		name   string
		values []int
		want   int
	}{
		{name: "empty", values: []int{}, want: 0},
		{name: "single", values: []int{7}, want: 7},
		{name: "many", values: []int{1, 2, 3, 4}, want: 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := UnfurlAndSum(tt.values)
			if got != tt.want {
				t.Fatalf("UnfurlAndSum() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSafeDivide(t *testing.T) {
	got, err := SafeDivide(10, 2)
	if err != nil || got != 5 {
		t.Fatalf("expected 5,nil got %d,%v", got, err)
	}

	_, err = SafeDivide(10, 0)
	if err == nil {
		t.Fatal("expected error on divide by zero")
	}
}

func TestFactorial(t *testing.T) {
	got, err := Factorial(5)
	if err != nil || got != 120 {
		t.Fatalf("expected 120,nil got %d,%v", got, err)
	}

	_, err = Factorial(-1)
	if err == nil {
		t.Fatal("expected error for negative factorial")
	}
}
