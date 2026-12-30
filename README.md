# import-api: Lists from Excel, CSV and phone contacts

**[Example](https://sornisith.github.io/example/import-api)**

Reads a list that a user uploads or pastes, for example guests, products or students. It finds the columns by their titles, also in Khmer, and marks names that are there twice. No other libraries are needed.

## Configuration

```go
lists := importapi.New(importapi.Config{Columns: []importapi.Column{
	{Key: "name", Names: []string{"guest", "ឈ្មោះ"}},
	{Key: "phone", Names: []string{"tel", "លេខទូរស័ព្ទ"}},
}})
err := lists.Init()

rows, err := lists.Read("guests.xlsx", content)
for _, row := range rows {
	fmt.Println(row.Values["name"], row.Values["phone"], row.Double)
}
```

### Config

| Field | Type | Default |
| --- | --- | --- |
| `Columns` | `[]Column` | required; the first one must have a value and finds doubles |
| `Column.Key` | `string` | required: `"name"` |
| `Column.Names` | `[]string` | none; other titles of the column |
| `MaxRows` | `int` | `5000` |

## Custom

```go
// upload with gin: show the rows first, save them after the user agrees
r.POST("/import", auth.RequireAuth(), func(c *gin.Context) {
	file, err := c.FormFile("file")
	// open and read it to content
	rows, err := lists.Read(file.Filename, content)
	var problem importapi.Error
	if errors.As(err, &problem) {
		c.JSON(400, gin.H{"error": problem.Error()}) // a text for the user
		return
	}
	c.JSON(200, rows)
})

rows, err := lists.Read("", []byte(c.PostForm("text"))) // cells copied from Excel or Google Sheets
```

## API

- `importapi.New(config Config) *Module`, `(m *Module) Init() error`
- `(m *Module) Read(name string, content []byte) ([]Row, error)`
- `importapi.Row{Values map[string]string, Double bool}`
- `importapi.Error`: a problem that the user can fix
- `importapi.Same(a, b string) bool`: `"Sok  Dara"` and `"sok dara"`

## Files

| File | Notes |
| --- | --- |
| `.xlsx` | first visible sheet |
| `.csv` `.tsv` `.txt`, copied cells | comma, semicolon or tab; UTF-8 or UTF-16 |
| `.vcf` | phone contacts: columns `name`, `phone`, `email` |

## Limits

- Without titles in the first row, the columns are read in the order of `Columns`.
- Old `.xls` files and files with a password: the user gets a message to save them as `.xlsx`.
- Dates in Excel come as numbers. Phone numbers that Excel saved as numbers have lost the first `0`.
