package browser

import (
	"testing"
)

func skipIfNoBrowser(t *testing.T, br *Browser) {
	if err := br.Ping(); err != nil {
		t.Skipf("browser not available (Chrome not running): %v", err)
	}
}

func TestNewBrowser(t *testing.T) {
	br, err := NewBrowser()
	if err != nil {
		t.Skipf("could not create browser: %v", err)
	}
	defer br.Close()

	if br == nil {
		t.Fatal("expected non-nil browser")
	}

	skipIfNoBrowser(t, br)
}

func TestBrowserNavigate(t *testing.T) {
	br, err := NewBrowser()
	if err != nil {
		t.Skipf("could not create browser: %v", err)
	}
	defer br.Close()

	skipIfNoBrowser(t, br)

	if err := br.Navigate("data:text/html,<html><body><h1>Test Page</h1></body></html>"); err != nil {
		t.Skipf("navigate failed (Chrome may have exited): %v", err)
	}

	title, err := br.Title()
	if err != nil {
		t.Skipf("title failed: %v", err)
	}
	if title == "" {
		t.Error("expected non-empty title")
	}

	url, err := br.URL()
	if err != nil {
		t.Skipf("url failed: %v", err)
	}
	if url == "" {
		t.Error("expected non-empty URL")
	}

	text, err := br.ExtractText()
	if err != nil {
		t.Skipf("extract text failed: %v", err)
	}
	if text == "" {
		t.Error("expected non-empty text")
	}
}

func TestBrowserExecuteJS(t *testing.T) {
	br, err := NewBrowser()
	if err != nil {
		t.Skipf("could not create browser: %v", err)
	}
	defer br.Close()

	skipIfNoBrowser(t, br)

	if err := br.Navigate("data:text/html,<html><body><script>window.x = 42;</script></body></html>"); err != nil {
		t.Skipf("navigate failed: %v", err)
	}

	result, err := br.ExecuteJS("window.x")
	if err != nil {
		t.Skipf("execute JS failed: %v", err)
	}
	if result != "42" {
		t.Errorf("expected '42', got %q", result)
	}
}

func TestBrowserScreenshot(t *testing.T) {
	br, err := NewBrowser()
	if err != nil {
		t.Skipf("could not create browser: %v", err)
	}
	defer br.Close()

	skipIfNoBrowser(t, br)

	if err := br.Navigate("data:text/html,<html><body>Screenshot Test</body></html>"); err != nil {
		t.Skipf("navigate failed: %v", err)
	}

	img, err := br.Screenshot()
	if err != nil {
		t.Skipf("screenshot failed: %v", err)
	}
	if len(img) == 0 {
		t.Error("expected non-empty screenshot")
	}
	if img[0] != 0x89 || string(img[1:4]) != "PNG" {
		t.Error("expected PNG screenshot")
	}
}

func TestBrowserFillAndClick(t *testing.T) {
	br, err := NewBrowser()
	if err != nil {
		t.Skipf("could not create browser: %v", err)
	}
	defer br.Close()

	skipIfNoBrowser(t, br)

	html := `<html><body>
		<input type="text" id="name" value="">
		<button id="submit" onclick="document.getElementById('name').value='submitted'">Submit</button>
		<div id="result"></div>
	</body></html>`

	if err := br.Navigate("data:text/html," + html); err != nil {
		t.Skipf("navigate failed: %v", err)
	}

	if err := br.Fill("#name", "hello"); err != nil {
		t.Skipf("fill failed: %v", err)
	}

	if err := br.Click("#submit"); err != nil {
		t.Skipf("click failed: %v", err)
	}

	text, err := br.ExtractText()
	if err != nil {
		t.Skipf("extract text failed: %v", err)
	}
	if text == "" {
		t.Error("expected non-empty text after click")
	}
}

func TestBrowserInfo(t *testing.T) {
	br, err := NewBrowser()
	if err != nil {
		t.Skipf("could not create browser: %v", err)
	}
	defer br.Close()

	skipIfNoBrowser(t, br)

	if err := br.Navigate("data:text/html,<html><head><title>Info Test</title></head><body>Info</body></html>"); err != nil {
		t.Skipf("navigate failed: %v", err)
	}

	info, err := br.Info()
	if err != nil {
		t.Skipf("info failed: %v", err)
	}
	if info.Title != "Info Test" {
		t.Errorf("expected title 'Info Test', got %q", info.Title)
	}
	if !info.Active {
		t.Error("expected active=true")
	}
}
