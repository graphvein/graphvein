// Package order runs the check that the indexer's output does not depend on
// the order Go walks a map in. The check links all of testdata twice and
// takes about as long as all other tests of the indexer, so it has a test
// package of its own that runs beside them.
package order
