package main

import (
	"flag"
	"fmt"
	"html/template"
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

	render(w, "uploaded", uploaded)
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
	render(w, "index", nil)
}

// serveFiles serves the files under root, showing a mobile-friendly list for
// directories. Everything else, including directories that have an index.html,
// is left to http.FileServer.
func serveFiles(root http.FileSystem) http.Handler {
	fs := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			if entries, ok := listDir(root, r.URL.Path); ok {
				render(w, "list", listPage{Path: r.URL.Path, Entries: entries})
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

func render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := templates.ExecuteTemplate(w, name, data); err != nil {
		log.Println("render:", err)
	}
}

func formatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

var templates = template.Must(template.New("").Funcs(template.FuncMap{"size": formatSize}).Parse(`
{{define "head"}}<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.}}</title>
<style>
* { box-sizing: border-box; }
body { margin: 0; background: #f4f4f5; color: #18181b; font: 16px/1.5 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
main { max-width: 640px; margin: 0 auto; padding: 16px; }
h1 { font-size: 1.5rem; margin: 8px 0 16px; }
p { margin: 0 0 8px; }
.card { background: #fff; border-radius: 12px; padding: 16px; margin-bottom: 16px; box-shadow: 0 1px 3px rgba(0, 0, 0, .1); }
label { display: block; margin-bottom: 8px; font-weight: 600; }
input[type=file] { display: block; width: 100%; padding: 16px; font-size: 1rem; border: 2px dashed #a1a1aa; border-radius: 8px; background: #fafafa; }
input[type=file]::file-selector-button { margin-right: 12px; padding: 8px 12px; font-size: 1rem; border: 0; border-radius: 6px; background: #e4e4e7; }
.button { display: block; width: 100%; margin-top: 12px; padding: 14px; font: inherit; font-size: 1.1rem; font-weight: 600; text-align: center; text-decoration: none; color: #fff; background: #2563eb; border: 1px solid #2563eb; border-radius: 8px; cursor: pointer; }
.button:disabled { opacity: .6; }
.button.secondary { color: #2563eb; background: #fff; }
.card + .button { margin-top: 0; }
.path, .size, .empty { color: #71717a; }
.size { font-size: .9rem; white-space: nowrap; }
.files { list-style: none; margin: 0; padding: 0; }
.files li { border-top: 1px solid #e4e4e7; word-break: break-all; }
.files li:first-child { border-top: 0; }
.files a, .files li > span { display: flex; justify-content: space-between; gap: 12px; padding: 12px 4px; }
.files a { color: #2563eb; text-decoration: none; }
.files .empty { padding: 12px 4px; }
</style>
</head>
<body>
<main>
{{end}}

{{define "foot"}}</main>
</body>
</html>
{{end}}

{{define "index"}}{{template "head" "File Server"}}
<h1>File Server</h1>
<form class="card" method="post" action="/upload" enctype="multipart/form-data"
	onsubmit="var b = this.querySelector('button'); b.disabled = true; b.textContent = 'Uploading...';">
	<label for="upload">Choose files to upload</label>
	<input type="file" id="upload" name="upload" multiple required>
	<button type="submit" class="button">Upload</button>
</form>
<a class="button secondary" href="/serve/">View files</a>
{{template "foot"}}{{end}}

{{define "uploaded"}}{{template "head" "Upload complete"}}
<h1>Upload complete</h1>
<div class="card">
	<p>{{len .}} file(s) uploaded</p>
	<ul class="files">{{range .}}
		<li><span>{{.}}</span></li>{{end}}
	</ul>
</div>
<a class="button" href="/">Upload more</a>
<a class="button secondary" href="/serve/">View files</a>
{{template "foot"}}{{end}}

{{define "list"}}{{template "head" "Files"}}
<h1>Files</h1>
<p class="path">{{.Path}}</p>
<div class="card">
	<ul class="files">{{if ne .Path "/"}}
		<li><a href="../"><span>../</span></a></li>{{end}}{{range .Entries}}
		<li><a href="{{.Href}}"><span>{{.Name}}{{if .IsDir}}/{{end}}</span>{{if not .IsDir}}<span class="size">{{size .Size}}</span>{{end}}</a></li>{{else}}
		<li class="empty">No files yet</li>{{end}}
	</ul>
</div>
<a class="button" href="/">Upload files</a>
{{template "foot"}}{{end}}
`))
