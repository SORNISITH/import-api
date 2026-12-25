package importapi

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"strconv"
	"strings"
)

const (
	maxPart  = 50 << 20 // bytes of one part after unpacking, a small file can hide a huge one
	maxCells = 200      // columns of one row
)

var errExcel = Error("The Excel file cannot be read. Open it, save it again as .xlsx and try once more.")

// text [Private]: a text of Excel, in one piece or with formats.
type text struct {
	One  string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

// String [Public]: returns the whole text.
func (t text) String() string {
	all := t.One
	for _, run := range t.Runs {
		all += run.Text
	}
	return all
}

// readExcel [Private]: reads the first sheet, at most this many rows with content.
func readExcel(content []byte, most int) ([][]string, error) {
	files, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, errExcel
	}
	sheet, err := firstSheet(files)
	if err != nil {
		return nil, err
	}
	var texts []string
	err = each(files, "xl/sharedStrings.xml", "si", func(d *xml.Decoder, start xml.StartElement) error {
		var t text
		err := d.DecodeElement(&t, &start)
		texts = append(texts, t.String())
		return err
	})
	if err != nil {
		return nil, err
	}
	var rows [][]string
	err = each(files, sheet, "row", func(d *xml.Decoder, start xml.StartElement) error {
		var row struct {
			Cells []struct {
				Place string `xml:"r,attr"`
				Kind  string `xml:"t,attr"`
				Value string `xml:"v"`
				Text  text   `xml:"is"`
			} `xml:"c"`
		}
		if err := d.DecodeElement(&row, &start); err != nil {
			return err
		}
		var cells []string
		for i, c := range row.Cells {
			at := column(c.Place, i)
			if at >= maxCells {
				continue
			}
			for len(cells) <= at {
				cells = append(cells, "")
			}
			switch c.Kind {
			case "s":
				if n, err := strconv.Atoi(c.Value); err == nil && n >= 0 && n < len(texts) {
					cells[at] = texts[n]
				}
			case "inlineStr":
				cells[at] = c.Text.String()
			case "", "n":
				cells[at] = c.Value
				if n, err := strconv.ParseFloat(c.Value, 64); err == nil { // 1.2345678E7 is a phone number
					cells[at] = strconv.FormatFloat(n, 'f', -1, 64)
				}
			case "e": // #REF!
			default:
				cells[at] = c.Value
			}
		}
		if strings.TrimSpace(strings.Join(cells, "")) != "" {
			if rows = append(rows, cells); len(rows) > most {
				return io.EOF
			}
		}
		return nil
	})
	return rows, err
}

// firstSheet [Private]: finds the file of the first sheet that people can see.
func firstSheet(files *zip.Reader) (string, error) {
	id, target := "", ""
	err := each(files, "xl/workbook.xml", "sheet", func(_ *xml.Decoder, start xml.StartElement) error {
		at, state := "", ""
		for _, a := range start.Attr {
			switch {
			case a.Name.Local == "id" && a.Name.Space != "":
				at = a.Value
			case a.Name.Local == "state":
				state = a.Value
			}
		}
		if id == "" && state != "hidden" && state != "veryHidden" {
			id = at
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	err = each(files, "xl/_rels/workbook.xml.rels", "Relationship", func(_ *xml.Decoder, start xml.StartElement) error {
		values := map[string]string{}
		for _, a := range start.Attr {
			values[a.Name.Local] = a.Value
		}
		if values["Id"] == id {
			target = values["Target"]
		}
		return nil
	})
	if err != nil || target == "" {
		return "", errExcel
	}
	if strings.HasPrefix(target, "/") {
		return target[1:], nil
	}
	return path.Join("xl", target), nil
}

// each [Private]: runs fn for every element with this name in one part; a missing part is empty.
func each(files *zip.Reader, part, element string, fn func(*xml.Decoder, xml.StartElement) error) error {
	file, err := files.Open(part)
	if err != nil {
		return nil
	}
	defer file.Close()
	limited := &io.LimitedReader{R: file, N: maxPart}
	d := xml.NewDecoder(limited)
	for {
		token, err := d.Token()
		if start, ok := token.(xml.StartElement); err == nil && ok && start.Name.Local == element {
			err = fn(d, start)
		}
		if limited.N <= 0 {
			return Error("The Excel file is too big.")
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errExcel
		}
	}
}

// column [Private]: "C7" -> 2; without a place the number of the cell.
func column(place string, fallback int) int {
	n := 0
	for _, r := range place {
		if r < 'A' || r > 'Z' || n > maxCells {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	if n == 0 {
		return fallback
	}
	return n - 1
}
