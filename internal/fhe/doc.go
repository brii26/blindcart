// Package fhe wraps Lattigo CKKS: key generation, encoding, serialization and evaluation.
package fhe

// Keeps Lattigo pinned in go.mod until the wrapper uses it.
import _ "github.com/tuneinsight/lattigo/v6/schemes/ckks"
