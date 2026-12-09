// Command filtercompile compiles a itemfilter.yaml to NIP and
// reports fidelity (rule count, warnings, unmapped TODOs). Used to port
// the loot filter faithfully.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"d2rm.local/lilith/internal/itemfilter"
	"github.com/hectorgimenez/d2go/pkg/nip"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: filtercompile <itemfilter.yaml> [out.nip]")
		os.Exit(2)
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println("read:", err)
		os.Exit(1)
	}
	nipText, res, err := itemfilter.CompileToNIP(b)
	if err != nil {
		fmt.Println("compile:", err)
		os.Exit(1)
	}
	rules := 0
	for _, l := range res.Lines {
		if l != "" && l[0] != '/' {
			rules++
		}
	}
	fmt.Printf("compiled rules: %d\n", rules)
	fmt.Printf("warnings: %d\n", len(res.Warnings))
	for i, w := range res.Warnings {
		if i >= 40 {
			fmt.Printf("  ... (%d more)\n", len(res.Warnings)-40)
			break
		}
		fmt.Println("  !", w)
	}
	if len(res.TODO) > 0 {
		fmt.Printf("unmapped (TODO) kinds: %d\n", len(res.TODO))
		keys := make([]string, 0, len(res.TODO))
		for k := range res.TODO {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  TODO %s x%d\n", k, res.TODO[k])
		}
	}
	// Validate every generated line parses with the real NIP engine.
	bad := 0
	for i, l := range res.Lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "//") {
			continue
		}
		if _, err := nip.NewRule(l, "d2rm-filter.nip", i+1); err != nil {
			bad++
			if bad <= 15 {
				fmt.Printf("  PARSE ERR line %d: %v\n    %s\n", i+1, err, l)
			}
		}
	}
	fmt.Printf("parse errors: %d\n", bad)

	if len(os.Args) >= 3 {
		if err := os.WriteFile(os.Args[2], []byte(nipText), 0o644); err != nil {
			fmt.Println("write:", err)
			os.Exit(1)
		}
		fmt.Println("wrote", os.Args[2])
	}
}
