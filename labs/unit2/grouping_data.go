package unit2

import "strings"

// Student demonstrates structs.
type Student struct {
	Name  string
	Email string
}

// Result demonstrates embedded structs.
type Result struct {
	Student
	Marks map[string]int
}

// ArrayBasics returns a fixed-size array exercise output.
func ArrayBasics() [5]int {
	return [5]int{2, 4, 6, 8, 10}
}

// SliceOperations demonstrates composite literal, slicing, append, delete, range, and make.
func SliceOperations(seed []int) (head []int, merged []int, removed []int, grid [][]int) {
	work := append([]int(nil), seed...)
	if len(work) == 0 {
		work = []int{1, 2, 3, 4}
	}

	head = work[:2]
	merged = append(work, 99)

	removed = make([]int, 0, len(merged)-1)
	for i, v := range merged {
		if i == 1 {
			continue
		}
		removed = append(removed, v)
	}

	grid = make([][]int, 2)
	for i := range grid {
		row := make([]int, 3)
		for j := range row {
			row[j] = (i + 1) * (j + 1)
		}
		grid[i] = row
	}

	return head, merged, removed, grid
}

// BuildResult demonstrates map add/range/delete plus struct usage.
func BuildResult(name, email string, marks map[string]int) (Result, []string) {
	if marks == nil {
		marks = map[string]int{}
	}

	cleaned := map[string]int{}
	subjects := make([]string, 0, len(marks))
	for subject, score := range marks {
		s := strings.TrimSpace(subject)
		if s == "" {
			continue
		}
		cleaned[s] = score
		subjects = append(subjects, s)
	}

	delete(cleaned, "obsolete")

	return Result{
		Student: Student{Name: name, Email: strings.ToLower(strings.TrimSpace(email))},
		Marks:   cleaned,
	}, subjects
}

// AnonymousStructSummary demonstrates anonymous struct creation.
func AnonymousStructSummary(totalStudents int, course string) any {
	report := struct {
		Course  string
		Count   int
		Healthy bool
	}{
		Course:  course,
		Count:   totalStudents,
		Healthy: totalStudents > 0,
	}
	return report
}
