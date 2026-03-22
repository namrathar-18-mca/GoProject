package unit1

import "fmt"

// TemperatureC demonstrates creating your own type.
type TemperatureC float64

// ToFahrenheit demonstrates conversion (not casting in C-style terms).
func (t TemperatureC) ToFahrenheit() float64 {
	return float64(t)*9.0/5.0 + 32.0
}

// VariableAndControlFlowDemo covers variables, zero values, loops, and conditionals.
func VariableAndControlFlowDemo(limit int) (string, []int, int) {
	var label string // zero value: ""
	var total int    // zero value: 0

	if limit <= 0 {
		label = "no-values"
		return label, nil, total
	}

	label = "has-values"
	values := make([]int, 0, limit) // short declaration + make
	for i := 1; i <= limit; i++ {
		if i%2 == 0 {
			values = append(values, i)
			total += i
		}
	}

	return label, values, total
}

// PackageMessage demonstrates fmt package use.
func PackageMessage(name string) string {
	if name == "" {
		name = "Go"
	}
	return fmt.Sprintf("Welcome to %s programming fundamentals", name)
}
