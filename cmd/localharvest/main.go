package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

type fileJob struct {
	path string
	ext  string
}

type fileResult struct {
	line         string
	atoms        []wal.Atom
	compileReady int
}

func main() {
	rootDir := flag.String("dir", ".", "Comma-separated root directories to recursively harvest")
	outFile := flag.String("out", "LOCAL_HARVEST_REPORT.md", "Output markdown report path")
	flag.Parse()

	t0 := time.Now()
	_ = os.RemoveAll("./harvest_wal")
	_ = os.Remove("/tmp/harvest_hot.wal")
	_ = os.MkdirAll("./harvest_wal", 0755)

	chain := lineage.NewSingleLineageChain([]byte("LOCAL-WORKSPACE-HARVEST-GENESIS"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)

	skipDirs := map[string]bool{
		"node_modules": true, "target": true, "harvest_wal": true,
		"personal_os_wal": true, "recovered_wal": true, "media_out": true,
		"snap": true, "go": true, "__pycache__": true, "venv": true,
	}

	workers := runtime.NumCPU()
	jobs := make(chan fileJob, 256)
	results := make(chan fileResult, 256)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fset := token.NewFileSet()
			for j := range jobs {
				raw, err := os.ReadFile(j.path)
				if err != nil {
					continue
				}
				atoms, err := chain.AtomizeAndCommit(nil, 0xAF10, raw)
				if err != nil {
					continue
				}
				status := "SEALED"
				ready := 1
				if j.ext == ".go" {
					if _, err := parser.ParseFile(fset, j.path, raw, parser.AllErrors); err == nil {
						status = "PASS (Go AST)"
					} else {
						status = "NEEDS_CLEANUP"
						ready = 0
					}
				}
				results <- fileResult{
					line:         fmt.Sprintf("| `%s` | `%s` | %d | %s |\n", j.path, j.ext, len(atoms), status),
					atoms:        atoms,
					compileReady: ready,
				}
			}
		}()
	}

	go func() {
		for _, singleDir := range strings.Split(*rootDir, ",") {
			singleDir = strings.TrimSpace(singleDir)
			if singleDir == "" {
				continue
			}
			_ = filepath.WalkDir(singleDir, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					name := d.Name()
					if (strings.HasPrefix(name, ".") && name != "." && name != "..") || skipDirs[name] {
						return filepath.SkipDir
					}
					return nil
				}
				ext := strings.ToLower(filepath.Ext(path))
				if ext != ".go" && ext != ".c" && ext != ".h" && ext != ".py" && ext != ".rs" && ext != ".nix" && ext != ".md" && ext != ".sh" {
					return nil
				}
				info, err := d.Info()
				if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 512*1024 {
					return nil
				}
				jobs <- fileJob{path: path, ext: ext}
				return nil
			})
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	var report strings.Builder
	report.WriteString(fmt.Sprintf("# Multi-Core Local Harvest Report (`%s` | %d Workers)\n\n", *rootDir, workers))
	report.WriteString("| Local File | Ext | Atomized Slices | Status |\n| :--- | :---: | :---: | :--- |\n")

	var allAtoms []wal.Atom
	totalFiles, compileReady := 0, 0
	for res := range results {
		totalFiles++
		compileReady += res.compileReady
		allAtoms = append(allAtoms, res.atoms...)
		report.WriteString(res.line)
	}

	if len(allAtoms) > 0 {
		if eng, err := wal.OpenAtomEngine("/tmp/harvest_hot.wal", "./harvest_wal", 1<<16, 1<<18, -1); err == nil {
			const batch = 4096
			for i := 0; i < len(allAtoms); i += batch {
				end := i + batch
				if end > len(allAtoms) {
					end = len(allAtoms)
				}
				_, _ = eng.AppendAtoms(allAtoms[i:end])
			}
			eng.Close()
		}
	}

	seq, crc := chain.Head()
	elapsed := time.Since(t0).Seconds()
	report.WriteString(fmt.Sprintf("\n**Summary:** %d files -> %d `Atomus` records in %.2fs (`%d` CPU workers | `HeadSeq=%d` | `HeadCRC=0x%08X` | `CompileReady=%d`).\n",
		totalFiles, len(allAtoms), elapsed, workers, seq, crc, compileReady))
	_ = os.WriteFile(*outFile, []byte(report.String()), 0644)

	fmt.Printf("=== PARALLEL HARVEST COMPLETE (%.2fs on %d Cores): %d Files -> %d Atoms (HeadSeq=%d | CompileReady=%d) -> %s ===\n",
		elapsed, workers, totalFiles, len(allAtoms), seq, compileReady, *outFile)
}
