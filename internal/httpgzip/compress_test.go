package httpgzip

import (
	"bytes"
	"compress/gzip"
	"io"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestWorkerEncoderReusesAndReleasesWorkspace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var e uploadEncoder
		raw := bytes.Repeat([]byte("sample"), 2048)
		if len(e.encode(raw)) == 0 {
			t.Fatal("missing compressed upload")
		}
		state := func() (*gzip.Writer, *time.Timer) {
			e.mu.Lock()
			defer e.mu.Unlock()
			return e.writer, e.idle
		}
		first, _ := state()
		time.Sleep(45 * time.Second)
		e.encode(raw)
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if writer, _ := state(); writer == nil || writer != first {
			t.Fatal("active encoder not reused")
		}
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if writer, idle := state(); writer != nil || idle != nil {
			t.Fatal("idle encoder retained")
		}
	})
}

func TestParallelUploadsKeepIndependentBodies(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			input := bytes.Repeat([]byte{byte('a' + i)}, 1<<16)
			body := SmallerUpload(input)
			z, err := gzip.NewReader(bytes.NewReader(body))
			if err != nil {
				t.Error(err)
				return
			}
			defer z.Close()
			got, err := io.ReadAll(z)
			if err != nil || !bytes.Equal(got, input) {
				t.Error("shared encoder changed upload", err)
			}
		})
	}
	wg.Wait()
}
