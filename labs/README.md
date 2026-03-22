# Go Syllabus Lab Coverage

This folder contains explicit implementations for Unit-1 to Unit-5 topics.

## Unit 1: Programming Fundamentals
- File: `labs/unit1/fundamentals.go`
- Covered:
  - variables, values, types
  - custom type (`TemperatureC`)
  - conversion (`ToFahrenheit`)
  - `fmt` package usage (`PackageMessage`)
  - loops and conditionals (`VariableAndControlFlowDemo`)

## Unit 2: Grouping Data
- File: `labs/unit2/grouping_data.go`
- Covered:
  - array basics (`ArrayBasics`)
  - slice composite literal, slicing, append, delete pattern, `make`, range (`SliceOperations`)
  - multi-dimensional slice (`SliceOperations`)
  - map add/range/delete (`BuildResult`)
  - struct, embedded struct, anonymous struct (`Student`, `Result`, `AnonymousStructSummary`)

## Unit 3: Functions + Error Handling
- Files:
  - `labs/unit3/functions.go`
  - `labs/unit3/functions_test.go`
- Covered:
  - variadic params (`Sum`)
  - unfurling slice (`UnfurlAndSum`)
  - defer, panic, recover (`SafeDivide`)
  - methods + interfaces + polymorphism (`Shape`, `Rectangle`, `Circle`, `TotalArea`)
  - anonymous function/function expression (`Double`)
  - returning function + closure (`MakeCounter`)
  - callback (`Apply`)
  - recursion (`Factorial`)
  - error handling + logging (`ParsePositiveInt`)
  - table tests (`TestUnfurlAndSum_Table`)

## Unit 4: Pointers and Application
- Files:
  - `labs/unit4/pointers_json.go`
  - `labs/unit4/pointers_json_test.go`
- Covered:
  - pointers and method set behavior (`IncrementByValue`, `IncrementByPointer`)
  - passing/returning pointers (`NewCounter`)
  - JSON marshal/unmarshal (`MarshalRecord`, `UnmarshalRecord`)
  - bcrypt hash/verify (`HashPassword`, `VerifyPassword`)
  - unit tests + table tests

## Unit 5: Concurrency
- Files:
  - `labs/unit5/concurrency.go`
  - `labs/unit5/concurrency_test.go`
  - `scheduler/scheduler_concurrency_test.go`
- Covered:
  - wait group (`ConcurrentSquares`, `CountWithMutex`, `CountWithAtomic`)
  - mutex (`CountWithMutex`)
  - atomic (`CountWithAtomic`)
  - goroutines/channels (`GenerateNumbers`, `DoubleNumbers`)
  - directional channels (`<-chan int`)
  - range over channels (`Collect`)
  - select + timeout (`FirstResult`)
  - scheduler-level concurrent submit and dispatch tests

## Benchmarking
- Benchmark included in `labs/unit5/concurrency_test.go`:
  - `BenchmarkCountWithAtomic`

Run benchmark:

```bash
go test -bench . ./labs/unit5
```

## Test Commands

```bash
go test ./...
go test -cover ./labs/unit3
go test -cover ./labs/unit4
go test -cover ./labs/unit5
go test -cover ./scheduler
```

## Notes
- `golint` was installed but execution may be blocked by local Windows application-control policy.
- For race detector (`-race`) on Windows, a C compiler (e.g., GCC via MinGW) is required.
