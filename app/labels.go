package main

import (
	"strings"

	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo"
)

// The viewer's own labels live outside the shell's message catalogs: the
// viewer does not depend on the shell, so the shell hands each viewer the
// labels of the language it shows. English is the viewer's default and needs
// no override; Chinese uses the set below.

// chineseLabels are the Simplified Chinese viewer labels. Page is a format
// string.
func chineseLabels() pdf.Labels {
	return pdf.Labels{Document: "PDF 页面", Page: "第 %d 页", Copy: "复制", ZoomIn: "放大", ZoomOut: "缩小", FitWidth: "适应宽度", FitPage: "适应页面"}
}

// viewerLabels are the viewer's own menu and accessible names in the language
// the application shows now.
func viewerLabels() pdf.Labels {
	if strings.HasPrefix(strings.ToLower(mygo.App.Locale()), "zh") {
		return chineseLabels()
	}
	return pdf.Labels{}
}
