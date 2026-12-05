package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

func cors(fs http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		fs.ServeHTTP(w, r)
	}
}

var destDir string
var portNum int

func init() {
	flag.StringVar(&destDir, "d", "./", "Directory to serve or store uploaded files")
	flag.IntVar(&portNum, "p", 20768, "Port number to listen on")
}

func main() {
	flag.Parse()

	os.MkdirAll(destDir, os.ModePerm)

	http.Handle("/serve/", http.StripPrefix("/serve", cors(serveFiles(http.Dir(destDir)))))
	http.HandleFunc("/", index)
	http.HandleFunc("/upload", upload)
	log.Printf("File server started. port: %d, target directory: \"%s\"\n", portNum, destDir)
	http.ListenAndServe(fmt.Sprintf(":%d", portNum), nil)
}

func upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Allowed POST method only", http.StatusMethodNotAllowed)
		return
	}

	err := r.ParseMultipartForm(32 << 20) // maxMemory
	if err != nil {
		http.Error(w, "parse: "+err.Error(), http.StatusInternalServerError)
		return
	}

	fileheaders := r.MultipartForm.File["upload"]
	if len(fileheaders) == 0 {
		http.Error(w, "no files selected", http.StatusBadRequest)
		return
	}

	var uploaded []string
	for _, fileheader := range fileheaders {
		name, err := saveFile(fileheader)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		uploaded = append(uploaded, name)
	}

	render(w, "uploaded.html", uploaded)
}

// saveFile stores an uploaded file in destDir and returns the name it was saved as.
func saveFile(fileheader *multipart.FileHeader) (string, error) {
	file, err := fileheader.Open()
	if err != nil {
		return "", fmt.Errorf("open %s: %w", fileheader.Filename, err)
	}
	defer file.Close()

	destination := filepath.Base(fileheader.Filename)
	f, err := os.Create(filepath.Join(destDir, destination))
	if err != nil {
		return "", fmt.Errorf("create file %s: %w", destination, err)
	}
	defer f.Close()

	if _, err := io.Copy(f, file); err != nil {
		return "", fmt.Errorf("copy %s: %w", destination, err)
	}
	return destination, nil
}

func index(w http.ResponseWriter, r *http.Request) {
	render(w, "index.html", nil)
}

// serveFiles serves the files under root, showing a mobile-friendly list for
// directories. Everything else, including directories that have an index.html,
// is left to http.FileServer.
func serveFiles(root http.FileSystem) http.Handler {
	fs := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			if entries, ok := listDir(root, r.URL.Path); ok {
				render(w, "list.html", listPage{Path: r.URL.Path, Entries: entries})
				return
			}
		}
		fs.ServeHTTP(w, r)
	})
}

type listPage struct {
	Path    string
	Entries []dirEntry
}

type dirEntry struct {
	Name  string
	Href  string
	IsDir bool
	Size  int64
}

// listDir returns the entries of the directory name, directories first.
// ok is false when name is not a listable directory.
func listDir(root http.FileSystem, name string) (entries []dirEntry, ok bool) {
	d, err := root.Open(name)
	if err != nil {
		return nil, false
	}
	defer d.Close()

	if info, err := d.Stat(); err != nil || !info.IsDir() {
		return nil, false
	}
	if f, err := root.Open(path.Join(name, "index.html")); err == nil {
		f.Close()
		return nil, false
	}

	infos, err := d.Readdir(-1)
	if err != nil {
		return nil, false
	}
	for _, info := range infos {
		href := info.Name()
		if info.IsDir() {
			href += "/"
		}
		entries = append(entries, dirEntry{
			Name:  info.Name(),
			Href:  (&url.URL{Path: href}).String(),
			IsDir: info.IsDir(),
			Size:  info.Size(),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, true
}
