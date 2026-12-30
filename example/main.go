// Demo of import-api: go run ./example, then open http://127.0.0.1:8107
package main

import (
	_ "embed"
	"errors"
	"html/template"
	"io"
	"log"
	"net/http"

	importapi "github.com/SORNISITH/import-api"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

//go:embed index.html
var pageText string

var page = template.Must(template.New("page").Parse(pageText))

// check [Private]: stops the demo on a setup error.
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	r := gin.New()
	check(themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init())
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(c.Writer, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
			log.Print(err)
		}
	})
	lists := importapi.New(importapi.Config{Columns: []importapi.Column{
		{Key: "name", Names: []string{"guest", "ឈ្មោះ"}},
		{Key: "phone", Names: []string{"tel", "លេខទូរស័ព្ទ"}},
		{Key: "email"},
	}})
	check(lists.Init())
	r.POST("/read", func(c *gin.Context) {
		var name string
		var content []byte
		if fh, err := c.FormFile("file"); err == nil && fh.Filename != "" {
			f, err := fh.Open()
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			content, err = io.ReadAll(io.LimitReader(f, 2<<20))
			f.Close()
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			name = fh.Filename
		} else {
			content = []byte(c.PostForm("text"))
		}
		rows, err := lists.Read(name, content)
		if err != nil {
			var problem importapi.Error
			if errors.As(err, &problem) {
				c.JSON(http.StatusBadRequest, gin.H{"error": problem.Error()})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, rows)
	})
	check(r.Run("127.0.0.1:8107"))
}
