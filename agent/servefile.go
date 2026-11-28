package main

import (
	"errors"
	"net/http"
	"os"
	"syscall"
)

var errNotRegular = errors.New("not a regular file")

// openRegular opens p for reading without blocking and returns it only when
// the opened file is a regular file. O_NONBLOCK keeps a FIFO from hanging the
// open; the check is on the opened descriptor, not the path, so a FIFO or
// device swapped in after an earlier Stat cannot slip through.
func openRegular(p string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = errNotRegular
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, st, nil
}

// serveUntrustedFile serves a file at a path ZeroDesk did not create (an
// icon or wallpaper named by a package or the user's settings): only regular
// files, and never as a page of this origin (an SVG could carry script).
func serveUntrustedFile(w http.ResponseWriter, r *http.Request, p string) {
	f, st, err := openRegular(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}
