package api

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/1112145/open-mdm/internal/store"
)

// openCSV reads UTF-8 and UTF-16 files with commas, semicolons or tabs, which
// covers what Excel saves in every language.
func openCSV(r io.Reader) (*csv.Reader, []string, error) {
	b := bufio.NewReaderSize(r, 64<<10)
	if start, _ := b.Peek(2); bytes.Equal(start, []byte{0xff, 0xfe}) || bytes.Equal(start, []byte{0xfe, 0xff}) {
		b = bufio.NewReaderSize(transform.NewReader(b, unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder()), 64<<10)
	}
	if start, _ := b.Peek(3); bytes.Equal(start, []byte{0xef, 0xbb, 0xbf}) {
		_, _ = b.Discard(3)
	}
	head, err := b.Peek(64 << 10)
	if len(head) == 0 {
		return nil, nil, fmt.Errorf("%w: the file is empty", store.ErrInvalid)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, err
	}
	line, _, _ := bytes.Cut(head, []byte("\n"))
	c := csv.NewReader(b)
	c.Comma = ','
	for _, sep := range []byte{';', '\t'} {
		if bytes.Count(line, []byte{sep}) > bytes.Count(line, []byte{byte(c.Comma)}) {
			c.Comma = rune(sep)
		}
	}
	c.FieldsPerRecord = -1
	header, err := c.Read()
	if err != nil {
		return nil, nil, csvError(err)
	}
	seen := map[string]bool{}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
		if !utf8.ValidString(header[i]) {
			return nil, nil, fmt.Errorf(`%w: the file is not UTF-8; in Excel, save it as "CSV UTF-8"`, store.ErrInvalid)
		}
		if header[i] != "" && seen[header[i]] {
			return nil, nil, fmt.Errorf("%w: two columns are called %q", store.ErrInvalid, header[i])
		}
		seen[header[i]] = true
	}
	return c, header, nil
}

func csvError(err error) error {
	var p *csv.ParseError
	if errors.As(err, &p) {
		return fmt.Errorf("%w: line %d of the file: %w", store.ErrInvalid, p.StartLine, p.Err)
	}
	return err
}

type mapping struct {
	Source   string            `json:"source"`    // name of the source system
	IDColumn string            `json:"id_column"` // column with the source's own id
	Columns  map[string]string `json:"columns"`   // attribute -> column
}

// upload walks the form: the settings must come before the file, so that the
// file can be read as a stream.
func upload(w http.ResponseWriter, r *http.Request, settings any) (io.Reader, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	parts, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "send the file as multipart/form-data")
		return nil, "", false
	}
	for {
		p, err := parts.NextPart()
		if err != nil {
			writeError(w, http.StatusBadRequest, "the form has no file")
			return nil, "", false
		}
		switch p.FormName() {
		case "settings":
			if settings != nil {
				if err := json.NewDecoder(io.LimitReader(p, 1<<20)).Decode(settings); err != nil {
					writeError(w, http.StatusBadRequest, "invalid settings: "+err.Error())
					return nil, "", false
				}
			}
		case "file":
			return p, p.FileName(), true
		}
	}
}

func uploadFailed(w http.ResponseWriter, r *http.Request, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than %d MB; split it", maxUpload>>20))
		return
	}
	fail(w, r, err)
}

func (h *server) previewCSV(w http.ResponseWriter, r *http.Request) {
	file, _, ok := upload(w, r, nil)
	if !ok {
		return
	}
	c, header, err := openCSV(file)
	if err != nil {
		uploadFailed(w, r, err)
		return
	}
	rows := [][]string{}
	for len(rows) < 20 {
		row, err := c.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			uploadFailed(w, r, csvError(err))
			return
		}
		rows = append(rows, row)
	}
	writeJSON(w, map[string]any{"columns": header, "rows": rows})
}

func (h *server) importCSV(w http.ResponseWriter, r *http.Request) {
	var set mapping
	file, name, ok := upload(w, r, &set)
	if !ok {
		return
	}
	c, header, err := openCSV(file)
	if err != nil {
		uploadFailed(w, r, err)
		return
	}
	find := func(column string) int { return slices.Index(header, column) }
	id := find(set.IDColumn)
	if set.Source == "" || set.IDColumn == "" || id < 0 || len(set.Columns) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "give a source, the id column and at least one mapped column")
		return
	}
	at := map[string]int{}
	for attribute, column := range set.Columns {
		if at[attribute] = find(column); at[attribute] < 0 {
			writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("the file has no column %q", column))
			return
		}
	}
	line := int64(0)
	job, err := h.store.StartLoad(r.Context(), r.PathValue("domain"), name, who(r).Name, func() (store.Row, bool, error) {
		row, err := c.Read()
		if errors.Is(err, io.EOF) {
			return store.Row{}, false, nil
		}
		line++
		if err != nil {
			return store.Row{}, false, csvError(err)
		}
		out := store.Row{Record: store.Input{Source: set.Source, Attributes: map[string]string{}}}
		start, _ := c.FieldPos(0)
		out.Line = int64(start)
		cell := func(i int) string {
			if i >= len(row) {
				return ""
			}
			v := strings.TrimSpace(row[i])
			if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
				out.Error = "the line holds characters that are not UTF-8"
				return strings.ToValidUTF8(strings.ReplaceAll(v, "\x00", ""), "?")
			}
			return v
		}
		out.Record.SourceID = cell(id)
		for attribute, i := range at {
			if v := cell(i); v != "" {
				out.Record.Attributes[attribute] = v
			}
		}
		if len(row) > len(header) && out.Error == "" {
			out.Error = "the line has more cells than the header"
		}
		return out, true, nil
	})
	if err != nil {
		uploadFailed(w, r, err)
		return
	}
	accepted(w, job)
}

// badRows sends the refused rows as CSV, ready to correct and load again.
func (h *server) badRows(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	job, err := h.store.GetJob(r.Context(), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	m, err := h.store.Model(r.Context(), job.EntityType)
	if err != nil {
		fail(w, r, err)
		return
	}
	header := []string{"line", "problem", "source", "source_id"}
	known := map[string]bool{}
	for _, a := range m.Attributes {
		header = append(header, a.Name)
		known[a.Name] = true
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="refused-rows-%d.csv"`, id))
	_, _ = io.WriteString(w, "\ufeff") // tells Excel that this is UTF-8
	c := csv.NewWriter(w)
	_ = c.Write(append(header, "other"))
	after := int64(-1)
	for {
		rows, err := h.store.BadRows(r.Context(), id, after, 1000)
		if err != nil || len(rows) == 0 {
			break
		}
		for _, row := range rows {
			after = row.Line
			out := []string{strconv.FormatInt(row.Line, 10), row.Error, safeCell(row.Record.Source), safeCell(row.Record.SourceID)}
			for _, a := range m.Attributes {
				out = append(out, safeCell(row.Record.Attributes[a.Name]))
			}
			other := maps.Clone(row.Record.Attributes)
			maps.DeleteFunc(other, func(k, _ string) bool { return known[k] })
			rest := ""
			if len(other) > 0 {
				raw, _ := json.Marshal(other)
				rest = string(raw)
			}
			_ = c.Write(append(out, rest))
		}
	}
	c.Flush()
}

// safeCell stops a spreadsheet from running a cell as a formula. Phone numbers
// such as +84... are left alone.
func safeCell(v string) string {
	if v == "" || !strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return v
	}
	if strings.Trim(v, "+-0123456789 ().") == "" {
		return v
	}
	return "'" + v
}
