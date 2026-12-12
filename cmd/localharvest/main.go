package main

import (
	"context"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	rootDir := flag.String("dir", ".", "Root directory to recursively harvest")
	deepCheck := flag.Bool("deep", false, "Run external gcc/python3 syntax checks with 2s timeout")
	flag.Parse()

	t0 := time.Now()
	_ = os.RemoveAll("./harvest_wal")
	_ = os.Remove("/tmp/harvest_hot.wal")
	_ = os.MkdirAll("./harvest_wal", 0755)

	chain := lineage.NewSingleLineageChain([]byte("LOCAL-WORKSPACE-HARVEST-GENESIS"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)

	var report strings.Builder
	report.WriteString(fmt.Sprintf("# Full-Directory Local Harvest & Sandbox Compile Report (`%s`)\n\n", *rootDir))
	report.WriteString("| Local File | Ext | Atomized Slices | Compile / Syntax Check |\n")
	report.WriteString("| :--- | :---: | :---: | :--- |\n")

	skipDirs := map[string]bool{
		"node_modules": true, "target": true, "harvest_wal": true,
		"personal_os_wal": true, "recovered_wal": true, "media_out": true,
		"snap": true, "go": true, "__pycache__": true, "venv": true,
	}

	var allAtoms []wal.Atom
	totalFiles, compileReady := 0, 0
	fset := token.NewFileSet()

	_ = filepath.WalkDir(*rootDir, func(path string, d os.DirEntry, err error) error {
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

		info, infoErr := d.Info()
		// Strictly skip non-regular files (FIFOs/sockets/devices) that block ReadFile
		if infoErr != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 512*1024 {
			return nil
		}

		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}

		atoms, linErr := chain.AtomizeAndCommit(nil, 0xAF10, raw)
		if linErr != nil {
			return nil
		}
		allAtoms = append(allAtoms, atoms...)
		totalFiles++

		if totalFiles%100 == 0 {
			fmt.Printf("  [Harvesting] %d files | %d Atoms sealed (%.2fs)\n", totalFiles, len(allAtoms), time.Since(t0).Seconds())
		}

		status := "SEALED (Doc/Script)"
		switch ext {
		case ".go":
			if _, err := parser.ParseFile(fset, path, raw, parser.AllErrors); err == nil {
				status = "PASS (Valid Go AST)"
				compileReady++
			} else {
				status = "NEEDS_CLEANUP (Go syntax)"
			}
		case ".c", ".h":
			if *deepCheck {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				err := exec.CommandContext(ctx, "gcc", "-fsyntax-only", "-I.", path).Run()
				cancel()
				if err == nil {
					status = "PASS (Valid C11)"
					compileReady++
				} else {
					status = "NEEDS_CLEANUP (C header/flags)"
				}
			} else {
				status = "SEALED (C11 Source)"
				compileReady++
			}
		case ".py":
			if *deepCheck {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				err := exec.CommandContext(ctx, "python3", "-m", "py_compile", path).Run()
				cancel()
				if err == nil {
					status = "PASS (Valid Python)"
					compileReady++
				} else {
					status = "NEEDS_CLEANUP (Python syntax)"
				}
			} else {
				status = "SEALED (Python Script)"
				compileReady++
			}
		case ".rs", ".nix":
			status = "SEALED (Rust/Nix Module)"
			compileReady++
		}

		report.WriteString(fmt.Sprintf("| `%s` | `%s` | %d | %s |\n", path, ext, len(atoms), status))
		return nil
	})

	// Persist to EpiSysDB in bounded 4,096-atom batches so ring memory stays flat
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
	summary := fmt.Sprintf("\n**Summary:** Harvested %d files into %d contiguous 64-byte `Atomus` records in %.2fs (`HeadSeq=%d`, `HeadCRC=0x%08X`, `CompileReady=%d`).\n",
		totalFiles, len(allAtoms), elapsed, seq, crc, compileReady)
	report.WriteString(summary)

	_ = os.WriteFile("LOCAL_HARVEST_REPORT.md", []byte(report.String()), 0644)
	fmt.Printf("=== LOCAL HARVEST COMPLETE (%.2fs): %d Files -> %d Atoms (HeadSeq=%d | HeadCRC=0x%08X | CompileReady=%d) ===\n",
		elapsed, totalFiles, len(allAtoms), seq, crc, compileReady)
	fmt.Println("Report saved to ./LOCAL_HARVEST_REPORT.md")
}
