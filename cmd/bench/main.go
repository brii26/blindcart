// Command bench runs end-to-end accuracy, performance, and SIMD benchmarks.
package main

import (
	"log"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: bench <accuracy|perf|simd>")
	}
	switch os.Args[1] {
	case "accuracy":
		if err := runAccuracy(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "perf":
		if err := runPerf(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "simd":
		if err := runSIMD(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown subcommand %q (expected: accuracy, perf, simd)", os.Args[1])
	}
}
