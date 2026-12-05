package main

import (
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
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

	fs := http.FileServer(http.Dir(destDir))
	http.Handle("/serve/", http.StripPrefix("/serve", cors(fs)))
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

	var uploaded strings.Builder
	for _, fileheader := range fileheaders {
		if err := saveFile(fileheader); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		uploaded.WriteString("<li>" + html.EscapeString(fileheader.Filename) + "</li>")
	}

	w.Write([]byte(`
		<html>
			<head>
				<title>File upload</title>
			</head>
			<body>
				<p>success</p>
				<ul>` + uploaded.String() + `</ul>
				<a href="/serve">view files list</a>
				<br/>
				<a href="/">home</a>
			</body>
		</html>`))
}

func saveFile(fileheader *multipart.FileHeader) error {
	file, err := fileheader.Open()
	if err != nil {
		return fmt.Errorf("open %s: %w", fileheader.Filename, err)
	}
	defer file.Close()

	destination := filepath.Base(fileheader.Filename)
	f, err := os.Create(filepath.Join(destDir, destination))
	if err != nil {
		return fmt.Errorf("create file %s: %w", destination, err)
	}
	defer f.Close()

	if _, err := io.Copy(f, file); err != nil {
		return fmt.Errorf("copy %s: %w", destination, err)
	}
	return nil
}

func index(writer http.ResponseWriter, request *http.Request) {
	writer.Write([]byte(`
		<html>
			<head>
				<title>File upload</title>
			</head>
			<body>
				<form method="post" action="/upload" enctype="multipart/form-data">
					<input type="file" name="upload" multiple>
					<input type="submit">
				</form>
				<a href="/serve">view files list</a>
			</body>
		</html>`))
}
