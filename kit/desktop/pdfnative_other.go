//go:build !(darwin && cgo)

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zenmark-org/zenmd/engine/pagesetup"
)

func nativeSavePDF(application.Window, string, string, pagesetup.Setup) (int, error) {
	return 0, ErrPDFUnsupported
}

func nativeStampPDF(string, []string, []string, float64, float64) error { return ErrPDFUnsupported }

func pdfPageCount(string) int { return 0 }

func pdfPageInfo(string, int) (string, float64, float64, error) { return "", 0, 0, ErrPDFUnsupported }

func hasWindowServer() bool { return false }
