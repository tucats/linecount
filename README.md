# linecount
Simple counter for source lines in a directory tree

   linecount [-a] [-c] [-e pattern] [-h] [-o file] [-v] [path...]
   
Flags:
* -a include hidden directories (names starting with ".")
* -c include comments as source lines
* -e exclude files and directories whose name matches the pattern, such as
  `-e '*_test.go'`. Quote the pattern so the shell does not expand it. This
  can be given more than once.
* -h show the available options
* -o read the omit list from this file instead of `~/.linecount/omit.json`
* -v verbose output

Parameters
* path the path to scan. If not given, defaults to "."

## Omit list
Files that should never be counted can be listed in `~/.linecount/omit.json`, as
a JSON array of strings:

```json
[".obj", ".dsk", "vendor"]
```

A string that starts with "." omits files with that extension. Any other string
works like a pattern given with `-e`, so it can also match directories. Matching
is case-sensitive. If the file does not exist, nothing extra is omitted.

Use `-o file` to read a different list. It replaces the default list. Patterns
given with `-e` are always added to whichever list is used.
