package unit3

import (
	"errors"
	"fmt"
	"log"
	"strconv"
)

// Sum demonstrates variadic parameters.
func Sum(values ...int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

// UnfurlAndSum demonstrates unfurling a slice into variadic args.
func UnfurlAndSum(values []int) int {
	return Sum(values...)
}

// SafeDivide demonstrates defer, panic, and recover.
func SafeDivide(a, b int) (result int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("division failed: %v", r)
		}
	}()

	if b == 0 {
		panic("divide by zero")
	}

	return a / b, nil
}

// Shape demonstrates interfaces and polymorphism.
type Shape interface {
	Area() float64
}

type Rectangle struct {
	Width  float64
	Height float64
}

func (r Rectangle) Area() float64 {
	return r.Width * r.Height
}

type Circle struct {
	Radius float64
}

func (c Circle) Area() float64 {
	return 3.141592653589793 * c.Radius * c.Radius
}

// TotalArea demonstrates polymorphism through interface values.
func TotalArea(shapes ...Shape) float64 {
	total := 0.0
	for _, s := range shapes {
		total += s.Area()
	}
	return total
}

// Function expression example.
var Double = func(n int) int {
	return n * 2
}

// Returning a function + closure.
func MakeCounter(start int) func() int {
	current := start
	return func() int {
		current++
		return current
	}
}

// Callback example.
func Apply(value int, callback func(int) int) int {
	return callback(value)
}

// Recursion example.
func Factorial(n int) (int, error) {
	if n < 0 {
		return 0, errors.New("factorial undefined for negative values")
	}
	if n == 0 || n == 1 {
		return 1, nil
	}
	prev, err := Factorial(n - 1)
	if err != nil {
		return 0, err
	}
	return n * prev, nil
}

// ParsePositiveInt demonstrates error checking + logging.
func ParsePositiveInt(input string) (int, error) {
	v, err := strconv.Atoi(input)
	if err != nil {
		wrapped := fmt.Errorf("invalid integer %q: %w", input, err)
		log.Println(wrapped)
		return 0, wrapped
	}
	if v <= 0 {
		wrapped := fmt.Errorf("value must be positive: %d", v)
		log.Println(wrapped)
		return 0, wrapped
	}
	return v, nil
}
