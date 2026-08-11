package dashboard

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web/index.html web/assets/*
var webFiles embed.FS

type Handler struct {
	service *Service
	web     fs.FS
}

func NewHandler(service *Service) (http.Handler, error) {
	if service == nil {
		return nil, fmt.Errorf("dashboard service is required")
	}
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("open embedded dashboard assets: %w", err)
	}
	return &Handler{service: service, web: web}, nil
}

func (h *Handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	setSecurityHeaders(response.Header())
	if request.Method != http.MethodGet {
		response.Header().Set("Allow", http.MethodGet)
		writeJSONError(response, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if request.ContentLength > 0 {
		writeJSONError(response, http.StatusBadRequest, "request body is not allowed")
		return
	}

	switch {
	case request.URL.Path == "/":
		h.serveFile(response, "index.html", "text/html; charset=utf-8")
	case request.URL.Path == "/api/v1/dashboard":
		h.serveDashboard(response, request)
	case request.URL.Path == "/health":
		h.serveHealth(response)
	case request.URL.Path == "/ready":
		h.serveReady(response, request)
	case strings.HasPrefix(request.URL.Path, "/assets/"):
		h.serveAsset(response, request.URL.Path)
	default:
		writeJSONError(response, http.StatusNotFound, "not found")
	}
}

func (h *Handler) serveDashboard(response http.ResponseWriter, request *http.Request) {
	if len(request.URL.RawQuery) > 2048 {
		writeJSONError(response, http.StatusRequestURITooLong, "query is too long")
		return
	}
	allowed := map[string]bool{"month": true, "cohort": true, "selected-date": true, "analysis-start": true, "analysis-end": true, "group": true, "show-sum": true}
	for key, values := range request.URL.Query() {
		if !allowed[key] || (key != "group" && len(values) != 1) || len(values) == 0 {
			writeJSONError(response, http.StatusBadRequest, "unsupported or repeated query parameter")
			return
		}
	}
	parameters := request.URL.Query()
	groups, groupsProvided := parameters["group"]
	if groupsProvided {
		if len(groups) == 1 && groups[0] == "" {
			groups = []string{}
		} else {
			for _, group := range groups {
				if group == "" {
					writeJSONError(response, http.StatusBadRequest, "service group must not be empty")
					return
				}
			}
		}
	}
	showSum := false
	if parameters.Has("show-sum") {
		if parameters.Get("show-sum") != "1" {
			writeJSONError(response, http.StatusBadRequest, "show-sum must be 1")
			return
		}
		showSum = true
	}
	view, err := h.service.View(request.Context(), Query{
		Month:                 parameters.Get("month"),
		Cohort:                parameters.Get("cohort"),
		SelectedDate:          parameters.Get("selected-date"),
		AnalysisStart:         parameters.Get("analysis-start"),
		AnalysisEnd:           parameters.Get("analysis-end"),
		ServiceGroups:         groups,
		ServiceGroupsProvided: groupsProvided,
		ShowSum:               showSum,
	})
	if err != nil {
		var validationError *ValidationError
		if errors.As(err, &validationError) {
			writeJSONError(response, http.StatusBadRequest, validationError.Error())
			return
		}
		writeJSONError(response, http.StatusInternalServerError, "dashboard data is unavailable")
		return
	}
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(response).Encode(view)
}

func (h *Handler) serveHealth(response http.ResponseWriter) {
	writeStatusOK(response)
}

func (h *Handler) serveReady(response http.ResponseWriter, request *http.Request) {
	if err := h.service.CheckReadable(request.Context()); err != nil {
		writeJSONError(response, http.StatusServiceUnavailable, "database is not readable")
		return
	}
	writeStatusOK(response)
}

func writeStatusOK(response http.ResponseWriter) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(http.StatusOK)
	_, _ = response.Write([]byte("{\"status\":\"ok\"}\n"))
}

func (h *Handler) serveAsset(response http.ResponseWriter, path string) {
	name := strings.TrimPrefix(path, "/")
	contentType := ""
	switch {
	case strings.HasSuffix(name, ".css"):
		contentType = "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		contentType = "text/javascript; charset=utf-8"
	default:
		writeJSONError(response, http.StatusNotFound, "not found")
		return
	}
	h.serveFile(response, name, contentType)
}

func (h *Handler) serveFile(response http.ResponseWriter, name string, contentType string) {
	contents, err := fs.ReadFile(h.web, name)
	if err != nil {
		writeJSONError(response, http.StatusNotFound, "not found")
		return
	}
	response.Header().Set("Cache-Control", "no-cache")
	response.Header().Set("Content-Type", contentType)
	response.WriteHeader(http.StatusOK)
	_, _ = response.Write(contents)
}

func setSecurityHeaders(header http.Header) {
	header.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
}

func writeJSONError(response http.ResponseWriter, status int, message string) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(map[string]string{"error": message})
}
