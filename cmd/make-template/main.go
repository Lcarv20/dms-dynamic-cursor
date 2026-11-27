// Command make-template converts a coloured Xcursor theme into the two-ink
// template that cmd/cursor-recolor embeds.
//
//	go run ./cmd/make-template -in colour-theme.tar.gz -out cmd/cursor-recolor/assets/template.tar.gz
//
// The input is an archive whose root holds index.theme and cursors/, such as
// the "Material Bibata Cursor Classic" build this repository shipped before
// its template was made two-tone. Archive layout, entry order, modes and
// symlink targets are preserved; only cursor pixels change.
//
// A cursor that contains colour but has no role in pkg/template is reported as
// an error instead of being collapsed arbitrarily.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dms-dynamic-cursor/pkg/template"
	"dms-dynamic-cursor/pkg/xcursor"
)

func main() {
	in := flag.String("in", "", "source theme archive (.tar.gz) holding index.theme and cursors/")
	out := flag.String("out", "", "destination archive (.tar.gz), or \"-\" to only report")
	allow := flag.String("allow-colour", "crosshair", "comma-separated plain cursors that may keep colour (collapsed by red channel)")
	verbose := flag.Bool("v", false, "report every cursor file, not only the ones containing colour")
	flag.Parse()
	if *in == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*in, *out, strings.Split(*allow, ","), *verbose); err != nil {
		fmt.Fprintln(os.Stderr, "make-template:", err)
		os.Exit(1)
	}
}

func run(in, out string, allow []string, verbose bool) error {
	allowed := map[string]bool{}
	for _, name := range allow {
		if name = strings.TrimSpace(name); name != "" {
			allowed[name] = true
		}
	}

	src, err := os.Open(in)
	if err != nil {
		return err
	}
	defer src.Close()
	gzr, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("reading %s: %w", in, err)
	}
	defer gzr.Close()

	var buf bytes.Buffer
	gzw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gzw)
	tr := tar.NewReader(gzr)

	cursors, rewritten := 0, 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", in, err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			if err := tw.WriteHeader(hdr); err != nil {
				return fmt.Errorf("writing %s: %w", hdr.Name, err)
			}
			continue
		}

		content := make([]byte, hdr.Size)
		if _, err := io.ReadFull(tr, content); err != nil {
			return fmt.Errorf("reading %s: %w", hdr.Name, err)
		}

		if path.Dir(hdr.Name) == "cursors" && xcursor.IsXcursor(content) {
			name := path.Base(hdr.Name)
			role := template.RoleFor(name)
			st, err := template.Neutralize(content, role)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if st.Fallback > 0 && role == template.RolePlain && !allowed[name] {
				return fmt.Errorf("%s: %d coloured pixels in a cursor without a role; assign one in pkg/template or pass -allow-colour", name, st.Coloured)
			}
			cursors++
			rewritten += st.Rewritten
			if verbose || st.Coloured > 0 {
				fmt.Printf("  %-20s %-5s %8d coloured -> %8d rewritten", name, role, st.Coloured, st.Rewritten)
				if role == template.RoleBadge {
					fmt.Printf("   glyph %d px in %d/%d frames", st.Glyph, st.Glyphs, st.Frames)
				}
				if st.Fallback > 0 {
					fmt.Printf("   %d by red channel", st.Fallback)
				}
				fmt.Println()
			}
		}

		if err := tw.WriteHeader(hdr); err != nil {
			return fmt.Errorf("writing %s: %w", hdr.Name, err)
		}
		if _, err := tw.Write(content); err != nil {
			return fmt.Errorf("writing %s: %w", hdr.Name, err)
		}
	}
	if cursors == 0 {
		return fmt.Errorf("%s holds no cursors/ directory", in)
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gzw.Close(); err != nil {
		return err
	}
	fmt.Printf("%s: %d cursors, %d pixels rewritten, %d bytes\n", out, cursors, rewritten, buf.Len())

	if out == "-" {
		return nil
	}
	return writeAtomic(out, buf.Bytes())
}

// writeAtomic replaces dest only once the complete archive is on disk, so an
// interrupted run can never leave a truncated template behind.
func writeAtomic(dest string, data []byte) error {
	dir := filepath.Dir(dest)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(dest)+".*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, dest)
}
