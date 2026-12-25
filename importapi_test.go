package importapi

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

var lists = New(Config{MaxRows: 4, Columns: []Column{{Key: "name", Names: []string{"guest", "ឈ្មោះ"}}, {Key: "phone"}, {Key: "seats", Names: []string{"people"}}}})

func excel(parts map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range parts {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(body))
	}
	z.Close()
	return b.Bytes()
}

func book(sheet string) []byte {
	return excel(map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="x"><sheets><sheet name="old" state="hidden" r:id="rId1"/><sheet name="Guests" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>ឈ្មោះ</t></si><si><r><t>Sok </t></r><r><t>Dara</t></r><rPh><t>x</t></rPh></si><si><t>People</t></si></sst>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row><c t="inlineStr"><is><t>hidden</t></is></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml":   `<worksheet><sheetData>` + sheet + `</sheetData></worksheet>`,
	})
}

func TestRead(t *testing.T) {
	if err := lists.Init(); err != nil {
		t.Fatal(err)
	}
	qp := "BEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:;=E1=9E=8F;;;\r\nFN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:=E1=9E=8F=E1=\r\n=9E=B6\r\nTEL;CELL:012\r\nTEL;HOME:099\r\nEND:VCARD\r\nBEGIN:VCARD\nFN:Lim\\, Heng\nitem1.TEL;type=CELL:+855 1\n 2\nEND:VCARD\n"
	for name, test := range map[string]struct {
		file, want string
		content    []byte
	}{
		"excel":          {"a.xlsx", "Sok Dara|12345678|4 ", book(`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="str"><v>Phone</v></c></row><row r="2"/><row r="5"><c r="A5" t="s"><v>1</v></c><c r="C5"><v>4</v></c><c r="D5"><v>1.2345678E7</v></c></row>`)},
		"csv, no titles": {"a.csv", "Bopha|012|4 bopha||!", []byte("\ufeffBopha, 012, 4\r\n\r\n  bopha \r\n")},
		"semicolons":     {"a.csv", "A, B|1| ", []byte("Guest;Phone\n\"A, B\";1\n")},
		"copied cells":   {"", "A||7 ", []byte("A\t\t7\n")},
		"utf-16":         {"a.txt", "é|1| ", []byte("\xff\xfe\xe9\x00\t\x001\x00")},
		"contacts":       {"a.vcf", "តា|012| Lim, Heng|+855 12| ", []byte(qp)},
		"empty":          {"", "", nil},
	} {
		rows, err := lists.Read(test.file, test.content)
		got := ""
		for _, r := range rows {
			double := " "
			if r.Double {
				double = "!"
			}
			got += r.Values["name"] + "|" + r.Values["phone"] + "|" + r.Values["seats"] + double
		}
		if err != nil || got != test.want {
			t.Errorf("%s: %q, want %q, %v", name, got, test.want, err)
		}
	}
	bomb := book(`<row><c t="inlineStr"><is><t>` + strings.Repeat("a", maxPart+1) + `</t></is></c></row>`)
	for name, content := range map[string][]byte{"old excel": []byte("\xd0\xcf\x11\xe0"), "picture": []byte("\x89PNG\x00\x01"), "too many": []byte("a\nb\nc\nd\ne"), "no name": []byte("phone,seats\n1,2"), "broken": []byte("PK\x03\x04xx"), "bomb": bomb,
		"too many in Excel": book(strings.Repeat(`<row><c t="inlineStr"><is><t>a</t></is></c></row>`, 9))} {
		var known Error
		if rows, err := lists.Read("", content); !errors.As(err, &known) {
			t.Errorf("%s: %v %v", name, rows, err)
		}
	}
	if New(Config{}).Init() == nil || !Same("Sok  Dara", "sok dara") {
		t.Error("Init or Same")
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("a,b\n\"c"))
	f.Add(book(`<row><c r="ZZZZ9"><v>1</v></c></row>`))
	f.Fuzz(func(t *testing.T, content []byte) {
		if rows, err := lists.Read("", content); err == nil && len(rows) > 4 {
			t.Error(fmt.Sprint(rows))
		}
	})
}
