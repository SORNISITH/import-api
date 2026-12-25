// Package importapi:
//
//	lists := importapi.New(importapi.Config{Columns: []importapi.Column{{Key: "name", Names: []string{"name", "ឈ្មោះ"}}, {Key: "phone"}}})
//	err := lists.Init()
//	list, err := lists.Read("guests.xlsx", content)
//
// Reads: .xlsx  .csv  .tsv  .txt  .vcf  copied cells
package importapi

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Column [Public]: one value of a row.
type Column struct {
	Key   string   // "name"
	Names []string // {"guest", "ឈ្មោះ"}, titles in the file; the Key is always one
}

// Config [Public]: settings.
type Config struct {
	Columns []Column // required, the first one finds doubles; their order is used when the file has no titles
	MaxRows int      // 5000 (default)
}

// Row [Public]: one line of the file.
type Row struct {
	Values map[string]string // {"name": "Sok Dara", "phone": "012 345 678"}
	Double bool              // the first column is the same as in an earlier row
}

// Error [Public]: a problem with the file that the user can fix.
type Error string

// Error [Public]: returns the message.
func (e Error) Error() string { return string(e) }

// Module [Public]: reads lists.
type Module struct{ config Config }

// New [Public]: creates the reader.
func New(config Config) *Module {
	if config.MaxRows <= 0 {
		config.MaxRows = 5000
	}
	return &Module{config}
}

// Init [Public]: checks the settings.
func (m *Module) Init() error {
	if len(m.config.Columns) == 0 {
		return errors.New("import-api: Columns is required")
	}
	for _, c := range m.config.Columns {
		if c.Key == "" {
			return errors.New("import-api: a Column needs a Key")
		}
	}
	return nil
}

// Read [Public]: reads the rows of a file; name "" for text that was pasted.
func (m *Module) Read(name string, content []byte) ([]Row, error) {
	var cells [][]string
	var err error
	switch extension := strings.ToLower(filepath.Ext(name)); {
	case bytes.HasPrefix(content, []byte("PK\x03\x04")):
		cells, err = readExcel(content, m.config.MaxRows+1)
	case bytes.HasPrefix(content, []byte("\xd0\xcf\x11\xe0")):
		return nil, Error("This is an old or locked Excel file. Save it as .xlsx without a password.")
	case extension == ".vcf" || bytes.HasPrefix(bytes.TrimSpace(content), []byte("BEGIN:VCARD")):
		return m.rows(readContacts(plain(content)), []string{"name", "phone", "email"})
	default:
		text := plain(content)
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return nil, Error("Use an Excel file (.xlsx), a table (.csv), contacts (.vcf) or text.")
		}
		cells, err = readTable(text)
	}
	if err != nil {
		return nil, err
	}
	return m.rows(cells, nil)
}

// rows [Private]: gives the cells their names; titles nil = look at the first row.
func (m *Module) rows(cells [][]string, titles []string) ([]Row, error) {
	cells = slices.DeleteFunc(cells, func(row []string) bool { return strings.TrimSpace(strings.Join(row, "")) == "" })
	place := make([]int, len(m.config.Columns))
	find := func(row []string) (found bool) {
		for i, column := range m.config.Columns {
			place[i] = slices.IndexFunc(row, func(cell string) bool {
				return Same(column.Key, cell) || slices.ContainsFunc(column.Names, func(name string) bool { return Same(name, cell) })
			})
			found = found || place[i] >= 0
		}
		return found
	}
	if titles != nil {
		find(titles)
	} else if len(cells) > 0 && find(cells[0]) {
		cells = cells[1:]
	} else {
		for i := range place {
			place[i] = i
		}
	}
	if place[0] < 0 {
		return nil, Error(fmt.Sprintf("The column %q is missing.", m.config.Columns[0].Key))
	}
	if len(cells) > m.config.MaxRows {
		return nil, Error(fmt.Sprintf("%d rows at most.", m.config.MaxRows))
	}
	rows, seen := []Row{}, map[string]bool{}
	for _, cell := range cells {
		values := map[string]string{}
		for i, column := range m.config.Columns {
			if at := place[i]; at >= 0 && at < len(cell) {
				values[column.Key] = strings.TrimSpace(strings.ReplaceAll(cell[at], "\x00", ""))
			}
		}
		first := same(values[m.config.Columns[0].Key])
		if first == "" {
			continue
		}
		rows = append(rows, Row{Values: values, Double: seen[first]})
		seen[first] = true
	}
	return rows, nil
}

// same [Private]: a text without capital letters, double spaces and hidden letters, to compare it.
func same(text string) string {
	text = strings.NewReplacer("\u200b", "", "\ufeff", "", "\u00a0", " ").Replace(text)
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}

// Same [Public]: reports if two texts are the same for people: "Sok  Dara" and "sok dara".
func Same(a, b string) bool { return same(a) == same(b) }

// plain [Private]: returns UTF-8 text; Excel also saves UTF-16.
func plain(content []byte) string {
	order := binary.ByteOrder(nil)
	switch {
	case bytes.HasPrefix(content, []byte("\xff\xfe")):
		order = binary.LittleEndian
	case bytes.HasPrefix(content, []byte("\xfe\xff")):
		order = binary.BigEndian
	default:
		return strings.TrimPrefix(string(content), "\ufeff")
	}
	letters := make([]uint16, 0, len(content)/2)
	for i := 2; i+1 < len(content); i += 2 {
		letters = append(letters, order.Uint16(content[i:]))
	}
	return string(utf16.Decode(letters))
}

// readTable [Private]: reads text with tabs, commas or semicolons.
func readTable(text string) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes, r.TrimLeadingSpace = -1, true, true
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if strings.Contains(first, "\t") {
		r.Comma, r.TrimLeadingSpace = '\t', false
	} else if strings.Count(first, ";") > strings.Count(first, ",") {
		r.Comma = ';'
	}
	rows, err := r.ReadAll()
	if err != nil {
		return nil, Error("The table cannot be read: " + err.Error())
	}
	return rows, nil
}

// readContacts [Private]: reads name, phone and email of phone contacts.
func readContacts(text string) [][]string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.NewReplacer("=\n", "", "\n ", "", "\n\t", "").Replace(text) // long lines are folded
	var rows [][]string
	var person []string
	for line := range strings.SplitSeq(text, "\n") {
		name, value, _ := strings.Cut(line, ":")
		name = strings.ToUpper(name)
		if strings.Contains(name, "QUOTED-PRINTABLE") {
			if decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(value))); err == nil {
				value = string(decoded)
			}
		}
		value = strings.NewReplacer(`\,`, ",", `\;`, ";", `\n`, " ", `\\`, `\`).Replace(strings.TrimSpace(strings.ToValidUTF8(value, "")))
		name, _, _ = strings.Cut(name, ";")
		if at := strings.LastIndex(name, "."); at >= 0 { // "item1.TEL"
			name = name[at+1:]
		}
		at := slices.Index([]string{"FN", "TEL", "EMAIL"}, name)
		switch {
		case name == "BEGIN":
			person = make([]string, 3)
		case name == "END" && person != nil:
			rows, person = append(rows, person), nil
		case at >= 0 && person != nil && person[at] == "":
			person[at] = value
		}
	}
	return rows
}
