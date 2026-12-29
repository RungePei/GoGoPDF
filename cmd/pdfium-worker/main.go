// Command pdfium-worker is the out-of-process PDFium worker started by
// go-pdfium's multi_threaded pool. It must be built as a normal executable:
// `go run` / test binaries must not be used as the worker process.
package main

import "github.com/klippa-app/go-pdfium/multi_threaded/worker"

func main() {
	worker.StartWorker(nil)
}
