// Package filesv1 is the files/v1 contract: an app's superusers look at the files in its folder on the server. It only
// reads. Code folders and logs can be read and downloaded; of the data folder (pb_data) there are names and sizes.
//
// A wire contract at /api/_c/files/v1.
package filesv1

//go:generate go run pocketone.dev/ext/contracts/cmd/contractgen

import (
	"context"
	"net/http"
	"time"

	"pocketone.dev/ext/extkit"
)

// Files reads the files in the app's folder. Paths are relative to it, with forward slashes: "pb_hooks/main.pb.js".
//
// A provider answers superusers only, whatever the app's policy says about the scope. It never gives out what's in the data
// folder, .env files or the server's configuration, and follows no symbolic link.
//
//contract:id files/v1
//contract:title Files on the server
//contract:allows Read and download the app's code and log files, and see the names and sizes of the files in pb_data
type Files interface {
	// List lists a folder in the app's folder on the server: names, sizes and when each last changed, folders first. Leave
	// path empty for the app's folder itself. open says whether something can be read or downloaded; in pb_data nothing
	// can. A large folder comes in parts: pass next as after to get the one that follows.
	//
	//op: GET /
	List(ctx context.Context, a extkit.Auth, in ListInput) (List, error)

	// Read reads a text file: code, or a log. It returns up to limit bytes (65536 by default, at most 1048576) from
	// offset. A negative offset counts from the end, so -65536 is the end of a log. next is where the following part
	// starts; there is none at the end of the file.
	//
	//op: GET text
	Read(ctx context.Context, a extkit.Auth, in ReadInput) (Text, error)

	// Download downloads files and folders: one file as it is, several or a folder as a ZIP.
	//
	//op: GET download
	Download(ctx context.Context, a extkit.Auth, in DownloadInput) (extkit.RawOut, error)

	// Share makes a link that downloads files and folders: one file as it is, several or a folder as a ZIP. The link works
	// once, for five minutes, and needs no sign-in: whoever has it gets the files, so give it only to the person who asked. url
	// is a path on the app's own address.
	//
	//op: POST share read serving
	Share(ctx context.Context, a extkit.Auth, in DownloadInput) (Shared, error)

	// Fetch is the download a link leads to.
	//
	//op: GET share/{key} public proof=link
	Fetch(ctx context.Context, a extkit.Auth, in FetchInput) (extkit.RawOut, error)
}

// ListInput is which folder to list, and which part of it.
type ListInput struct {
	Path  string `json:"path,omitempty"`  // "" is the app's folder
	After string `json:"after,omitempty"` // the next of the part before; "" starts at the beginning
	Limit int    `json:"limit,omitempty"` // how many entries (default 200, at most 1000)
}

// List is a folder's list, or part of it.
type List struct {
	Path    string  `json:"path"`
	Open    bool    `json:"open"` // whether it can be downloaded as a whole; the app's folder itself can't
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`          // how many there are in the whole folder
	Next    string  `json:"next,omitempty"` // where the next part starts, for after; "" at the end
}

// What an entry is.
const (
	KindFolder = "folder"
	KindFile   = "file"
	KindLink   = "link"  // a symbolic link, which is never followed
	KindOther  = "other" // a socket, a device
)

// Entry is a file or folder in a list.
type Entry struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`           // KindFolder, KindFile, KindLink or KindOther
	Size     int64     `json:"size,omitempty"` // a file's, in bytes
	Modified time.Time `json:"modified"`
	Open     bool      `json:"open"`           // a file can be read and downloaded, a folder downloaded
	List     bool      `json:"list,omitempty"` // a folder's own list can be asked for
}

// ReadInput is which part of a file to read.
type ReadInput struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset,omitempty"` // in bytes; negative counts from the end
	Limit  int    `json:"limit,omitempty"`  // in bytes (default 65536, at most 1048576)
}

// Text is a file's text, or part of it: whole characters, and from the end whole lines.
type Text struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"` // the whole file's
	Modified time.Time `json:"modified"`
	Offset   int64     `json:"offset"`         // where Text starts in the file
	Next     int64     `json:"next,omitempty"` // where the next part starts; 0 at the end of the file
	Text     string    `json:"text"`
}

// DownloadInput is what to download.
type DownloadInput struct {
	Paths []string `json:"paths"` // files and folders; what's in a folder comes with it
}

// Shared is a download that's ready.
type Shared struct {
	URL     string    `json:"url"`
	Name    string    `json:"name"` // the download's file name
	Files   int       `json:"files"`
	Size    int64     `json:"size"` // of the files, before a ZIP makes them smaller
	Expires time.Time `json:"expires"`
}

// FetchInput is a link's key.
type FetchInput struct {
	Key string `json:"key"`
}

// Errors a provider returns, each with a message of its own.
var (
	// ErrNotFound: nothing is there, or nothing this contract shows.
	ErrNotFound = &extkit.Error{Code: "not_found", Message: "there's no such file or folder", Status: http.StatusNotFound}
	// ErrClosed: it's there, and can't be opened: in the data folder, a secret, a link.
	ErrClosed = &extkit.Error{Code: "closed", Message: "that can't be opened or downloaded", Status: http.StatusForbidden}
	// ErrNotText: the file isn't text; it can be downloaded.
	ErrNotText = &extkit.Error{Code: "not_text", Message: "that isn't a text file", Status: http.StatusUnsupportedMediaType}
	// ErrTooLarge: more than a ZIP may hold.
	ErrTooLarge = &extkit.Error{Code: "too_large", Message: "that's more than a ZIP can hold", Status: http.StatusRequestEntityTooLarge}
)
