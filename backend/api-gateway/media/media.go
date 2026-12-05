// Package media serves post media straight out of Postgres.
//
// The hosted deployment has no object store, so a post's media_url points back
// here: /media/{id} resolves through post-service to the stored bytes. Uploads
// arrive from the Next.js proxy, which keeps the browser same-origin, and reads
// are plain <img>/<video> requests. Rows are immutable, so both responses are
// cacheable forever.
package media

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/chetansachan/socialflow/api-gateway/auth"
	socialflowpb "github.com/chetansachan/socialflow/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// maxUploadBytes matches post-service's store budget.
	maxUploadBytes = 10 << 20
	// formOverhead leaves room for multipart boundaries and headers; the
	// file itself is still limited to maxUploadBytes.
	formOverhead = 512 << 10
)

// Upload accepts one multipart file and answers in Cloudinary's shape
// ({secure_url, public_id, bytes}), which is what the composer already reads.
func Upload(client socialflowpb.PostServiceClient, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			writeCORS(w)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST, OPTIONS")
			writeError(w, http.StatusMethodNotAllowed, "upload with POST")
			return
		}
		// Bytes cost database space for as long as the post lives, so an upload
		// has to come from a signed-in session. Reads stay open: an <img> tag
		// cannot carry a bearer token, and a post's media is as public as the
		// post itself.
		if _, ok := auth.FromContext(r.Context()); !ok {
			writeError(w, http.StatusUnauthorized, "sign in to upload media")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+formOverhead)
		if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, uploadLimitMessage())
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "attach the file as the \"file\" field")
			return
		}
		defer file.Close()

		// One byte past the budget is enough to know it is too big, and it
		// keeps a 64 MB video from being read into memory first.
		data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "could not read the upload")
			return
		}
		if len(data) > maxUploadBytes {
			writeError(w, http.StatusRequestEntityTooLarge, uploadLimitMessage())
			return
		}

		stored, err := client.StoreMedia(r.Context(), &socialflowpb.StoreMediaRequest{
			Data:        data,
			ContentType: header.Header.Get("Content-Type"),
			FileName:    header.Filename,
		})
		if err != nil {
			logger.Warn("media upload rejected", "error", err)
			writeError(w, httpStatusFor(err), grpcMessage(err))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		writeCORS(w)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"secure_url": publicBase(r) + "/media/" + stored.GetId(),
			"public_id":  stored.GetId(),
			"bytes":      stored.GetSize(),
			"format":     strings.TrimPrefix(stored.GetContentType(), "image/"),
		})
	}
}

// Read streams one stored file. It is public by design: an <img> tag cannot
// carry an Authorization header, and a post's media is as public as the post.
func Read(client socialflowpb.PostServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "read with GET")
			return
		}

		id := strings.TrimPrefix(r.URL.Path, "/media/")
		if id == "" || strings.Contains(id, "/") {
			writeError(w, http.StatusNotFound, "no such media")
			return
		}

		etag := `"` + id + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}

		stored, err := client.ReadMedia(r.Context(), &socialflowpb.ReadMediaRequest{Id: id})
		if err != nil {
			if status.Code(err) == codes.NotFound {
				writeError(w, http.StatusNotFound, "no such media")
				return
			}
			writeError(w, httpStatusFor(err), grpcMessage(err))
			return
		}

		w.Header().Set("Content-Type", stored.GetContentType())
		w.Header().Set("Content-Length", strconv.Itoa(len(stored.GetData())))
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(stored.GetData())
	}
}

// publicBase builds the absolute URL a stored file is reachable at. The
// public host is what the browser used, so a custom domain needs no config.
func publicBase(r *http.Request) string {
	scheme := "https"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	} else if r.TLS == nil && strings.HasPrefix(r.Host, "localhost") {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

func uploadLimitMessage() string {
	return "media must be at most " + strconv.Itoa(maxUploadBytes>>20) + " MB"
}

func writeCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func writeError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": message})
}

func httpStatusFor(err error) int {
	switch status.Code(err) {
	case codes.InvalidArgument, codes.FailedPrecondition:
		return http.StatusBadRequest
	case codes.Unavailable, codes.DeadlineExceeded:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func grpcMessage(err error) string {
	if s, ok := status.FromError(err); ok {
		return s.Message()
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return "upload was truncated"
	}
	return "upload failed"
}
