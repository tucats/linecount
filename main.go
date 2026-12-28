package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var files = 0
var commentCount = 0

var LineCount = map[string]int{}
var FileCount = map[string]int{}

var verbose = false
var ignoreComments = true
var ignoreHiddenDirectories = true

// File name patterns given with -e or in the omit list. Any file or directory
// whose name matches is not counted.
var excludePatterns = []string{}

// File name patterns made from the extensions in the omit list, such as "*.obj"
// for ".obj". These apply only to files, not to directories.
var excludeFilePatterns = []string{}

var commentForKind = map[string]string{
	"ego":  "//",
	"go":   "//",
	"sh":   "#",
	"json": "//",
}

var ignoreKinds = map[string]bool{
	"DS_Store":                 true,
	"db-wal":                   true,
	"db-shm":                   true,
	"exe":                      true,
	"db":                       true,
	"png":                      true,
	"jpeg":                     true,
	"jpg":                      true,
	"pdf":                      true,
	"log":                      true,
	"sum":                      true,
	"mod":                      true,
	"crt":                      true,
	"csr":                      true,
	"key":                      true,
	"openapi-generator-ignore": true,
	"gitignore":                true,
	"zip":                      true,
	"gz":                       true,
	"dsk":                      true,
}

var ignorePaths = map[string]bool{
	".git":    true,
	".vscode": true,
	".github": true,
	".Trash":  true,
	".docker": true,
}

// Count the lines in the file.
func count(file string) error {
	kind := strings.TrimPrefix(filepath.Ext(file), ".")
	base := filepath.Base(file)

	if kind == "" {
		return nil
	}

	if ignoreKinds[kind] {
		return nil
	}

	if base == "" {
		kind = "text"
	}

	if verbose {
		fmt.Printf("Scanning %s\n", file)
	}

	FileCount[kind] = FileCount[kind] + 1

	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	files = files + 1
	lineCount := 0

	text := strings.Split(string(b), "\n")
	for _, line := range text {
		shortLine := strings.TrimSpace(line)
		if len(shortLine) == 0 {
			continue
		}

		if ignoreComments {
			skip := false

			for fileKind, comment := range commentForKind {
				if fileKind == kind && strings.HasPrefix(shortLine, comment) {
					skip = true

					break
				}
			}

			if skip {
				commentCount++

				continue
			}
		}

		lineCount++
	}

	LineCount[kind] = LineCount[kind] + lineCount

	return nil
}

func scan(paths []string) error {
	for _, path := range paths {
		fullPath, err := filepath.Abs(path)
		if err != nil {
			return err
		}

		entries, err := os.ReadDir(fullPath)
		if err != nil {
			return err
		}

		for _, entry := range entries {
			name := entry.Name()
			file := filepath.Join(fullPath, name)

			if excluded(name, entry.IsDir()) {
				if verbose {
					fmt.Printf("Excluding %s\n", file)
				}

				continue
			}

			if entry.IsDir() {
				if ignoreHiddenDirectories && strings.HasPrefix(name, ".") {
					continue
				}

				if ignorePaths[name] {
					continue
				}

				err = scan([]string{file})
			} else if isRegularFile(file, entry) {
				err = count(file)
			} else if verbose {
				fmt.Printf("Skipping %s (not a regular file)\n", file)
			}

			if err != nil {
				return err
			}
		}
	}

	return nil
}

// isRegularFile reports whether the directory entry is a file whose lines can
// be read. A symbolic link is resolved first: a link to a file is counted, but
// a link to a directory is not followed (its name may look like a file name,
// such as "current.v2", and following it risks loops and counting files twice).
// Broken links, sockets, pipes, and devices are not regular files.
func isRegularFile(file string, entry os.DirEntry) bool {
	if entry.Type().IsRegular() {
		return true
	}

	if entry.Type()&os.ModeSymlink == 0 {
		return false
	}

	info, err := os.Stat(file)

	return err == nil && info.Mode().IsRegular()
}

// excluded reports whether the file or directory name matches any of the
// patterns given with the -e option or in the omit list.
func excluded(name string, isDir bool) bool {
	if matchesAny(excludePatterns, name) {
		return true
	}

	return !isDir && matchesAny(excludeFilePatterns, name)
}

func matchesAny(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if matched, _ := filepath.Match(pattern, name); matched {
			return true
		}
	}

	return false
}

// loadOmitList reads the list of files to omit, which is a JSON array of
// strings. A string that starts with "." is an extension, such as ".obj", and
// omits files whose names end with it. Any other string is a name or pattern
// that works the same way as one given with -e.
//
// If file is empty, the default ~/.linecount/omit.json is used, and it is not
// an error for that file to be missing.
func loadOmitList(file string) error {
	optional := false

	if file == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}

		file = filepath.Join(home, ".linecount", "omit.json")
		optional = true
	}

	b, err := os.ReadFile(file)
	if err != nil {
		if optional && errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("cannot read omit list: %w", err)
	}

	var items []string
	if err := json.Unmarshal(b, &items); err != nil {
		return fmt.Errorf("omit list %s must be a JSON array of strings: %w", file, err)
	}

	for _, item := range items {
		if _, err := filepath.Match(item, ""); err != nil {
			return fmt.Errorf("omit list %s has an invalid pattern %q", file, item)
		}

		if strings.HasPrefix(item, ".") {
			excludeFilePatterns = append(excludeFilePatterns, "*"+item)
		} else {
			excludePatterns = append(excludePatterns, item)
		}
	}

	if verbose {
		fmt.Printf("Using omit list %s\n", file)
	}

	return nil
}

const usageText = `Usage: linecount [options] [path...]

Count the non-blank source lines in a directory tree, by file extension.
If no path is given, the current directory is scanned.

Options:
  -a           include hidden directories (names starting with ".")
  -c           count comment lines as source lines
  -e pattern   exclude files and directories whose name matches the pattern,
               such as -e '*_test.go'. Quote the pattern so the shell does
               not expand it. May be given more than once.
  -h           show this help text
  -o file      read the list of files to omit from this file instead of
               ~/.linecount/omit.json
  -v           verbose output

The omit list is a JSON array of strings, such as [".obj", ".dsk", "vendor"].
A string that starts with "." omits files with that extension. Any other
string works like a pattern given with -e. Matching is case-sensitive.
`

// usageError reports a problem with the command line and exits.
func usageError(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "linecount: "+format+"\n", args...)
	fmt.Fprintln(os.Stderr, "Use \"linecount -h\" to see the options.")
	os.Exit(2)
}

func main() {
	start := time.Now()
	pathList := make([]string, 0)
	omitFile := ""

	for index := 1; index < len(os.Args); index++ {
		arg := os.Args[index]

		switch {
		case arg == "-h" || arg == "--help":
			fmt.Print(usageText)

			return

		case arg == "-a":
			ignoreHiddenDirectories = false

		case arg == "-v":
			verbose = true

		case arg == "-c":
			ignoreComments = false

		case arg == "-e":
			index++
			if index >= len(os.Args) {
				usageError("option -e requires a pattern")
			}

			pattern := os.Args[index]
			if _, err := filepath.Match(pattern, ""); err != nil {
				usageError("invalid -e pattern %q", pattern)
			}

			excludePatterns = append(excludePatterns, pattern)

		case arg == "-o":
			index++
			if index >= len(os.Args) || os.Args[index] == "" {
				usageError("option -o requires a file name")
			}

			omitFile = os.Args[index]

		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			usageError("unknown option %s", arg)

		default:
			pathList = append(pathList, arg)
		}
	}

	if len(pathList) == 0 {
		pathList = []string{"."}
	}

	if err := loadOmitList(omitFile); err != nil {
		fmt.Fprintf(os.Stderr, "linecount: %v\n", err)
		os.Exit(1)
	}

	err := scan(pathList)
	if err != nil {
		fmt.Printf("Error: %v", err)
	} else {
		if verbose {
			fmt.Printf("Scanning completed in %s\n", time.Since(start).String())
		}

		extensions := make([]string, 0)
		for k := range LineCount {
			extensions = append(extensions, k)
		}

		sort.Strings(extensions)

		if verbose {
			fmt.Println()
		}

		fmt.Printf("%-16s   %7s   %s\n", "Extension", "Lines", "Files")

		for _, k := range extensions {
			fmt.Printf("%-16s   %7d   %5d\n", k, LineCount[k], FileCount[k])
		}

		if verbose && ignoreComments && commentCount > 0 {
			fmt.Printf("\nIgnored %d comment lines\n", commentCount)
		}
	}
}
