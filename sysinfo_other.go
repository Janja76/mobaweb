//go:build !linux

package main

func diskSpace(dir string) (free, total int64) { return 0, 0 }
