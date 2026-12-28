//go:build ignore

// Merge Go cover profiles by keeping the highest hit count for each block.
package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintf(os.Stderr, "usage: go run scripts/merge-cover.go out.out in.out [in.out...]\n")
		os.Exit(2)
	}
	outPath := os.Args[1]
	blocks := map[string]int{}
	mode := "atomic"
	for _, path := range os.Args[2:] {
		if err := readProfile(path, &mode, blocks); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
	}
	keys := make([]string, 0, len(blocks))
	for k := range blocks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "mode: %s\n", mode)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s %d\n", k, blocks[k])
	}
	if err := os.WriteFile(outPath, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func readProfile(path string, mode *string, blocks map[string]int) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "mode:") {
			*mode = strings.TrimSpace(strings.TrimPrefix(line, "mode:"))
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return fmt.Errorf("%s:%d: invalid cover line", path, lineNo)
		}
		count, err := strconv.Atoi(fields[2])
		if err != nil {
			return fmt.Errorf("%s:%d: %w", path, lineNo, err)
		}
		key := fields[0] + " " + fields[1]
		if prev, ok := blocks[key]; !ok || count > prev {
			blocks[key] = count
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}
