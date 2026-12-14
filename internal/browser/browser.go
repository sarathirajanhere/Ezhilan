package browser

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/chromedp/chromedp"
)

// Browser represents a controlled browser session.
type Browser struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// NewBrowser creates a new headless browser instance.
func NewBrowser() (*Browser, error) {
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:],
			chromedp.ExecPath("/usr/bin/google-chrome-stable"),
			chromedp.UserDataDir("/tmp/ezhilan-chrome-userdata"),
		)...,
	)

	ctx, cancel := chromedp.NewContext(allocCtx, chromedp.WithLogf(log.Printf))

	return &Browser{
		ctx:    ctx,
		cancel: cancel,
	}, nil
}

// Close shuts down the browser.
func (b *Browser) Close() {
	if b.cancel != nil {
		b.cancel()
	}
}

// runVoid executes a chromedp action that returns no value.
func (b *Browser) runVoid(action chromedp.Action[chromedp.Void]) error {
	ctx, cancel := context.WithTimeout(b.ctx, 30*time.Second)
	defer cancel()
	_, err := chromedp.Run(ctx, action)
	return err
}

// runResult executes a chromedp action and returns the result.
func runResult[T any](ctx context.Context, action chromedp.Action[T]) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return chromedp.Run(ctx, action)
}

// Navigate loads a URL.
func (b *Browser) Navigate(url string) error {
	if err := b.runVoid(chromedp.Navigate(url)); err != nil {
		return fmt.Errorf("navigate to %s: %w", url, err)
	}
	return b.runVoid(chromedp.WaitReady("body"))
}

// Click clicks an element matching the selector.
func (b *Browser) Click(selector string) error {
	if err := b.runVoid(chromedp.WaitVisible(selector)); err != nil {
		return fmt.Errorf("wait visible %s: %w", selector, err)
	}
	return b.runVoid(chromedp.Click(selector, chromedp.NodeVisible))
}

// Fill fills an input field matching the selector with text.
func (b *Browser) Fill(selector, text string) error {
	if err := b.runVoid(chromedp.WaitVisible(selector)); err != nil {
		return fmt.Errorf("wait visible %s: %w", selector, err)
	}
	return b.runVoid(chromedp.SendKeys(selector, text, chromedp.NodeVisible))
}

// Screenshot captures a screenshot of the current page.
func (b *Browser) Screenshot() ([]byte, error) {
	return runResult(b.ctx, chromedp.CaptureScreenshot())
}

// ExtractText extracts visible text from the page body.
func (b *Browser) ExtractText() (string, error) {
	return runResult(b.ctx, chromedp.Text("body", chromedp.NodeVisible))
}

// ExecuteJS runs JavaScript in the page context and returns the result.
func (b *Browser) ExecuteJS(script string) (string, error) {
	return runResult(b.ctx, chromedp.EvaluateAsDevTools[string](script))
}

// Title returns the page title.
func (b *Browser) Title() (string, error) {
	return runResult(b.ctx, chromedp.Title())
}

// URL returns the current page URL.
func (b *Browser) URL() (string, error) {
	return runResult(b.ctx, chromedp.Location())
}

// SessionInfo returns information about the current browser session.
type SessionInfo struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Active bool   `json:"active"`
}

// Info returns the current page info.
func (b *Browser) Info() (*SessionInfo, error) {
	url, err := b.URL()
	if err != nil {
		return nil, err
	}
	title, err := b.Title()
	if err != nil {
		return nil, err
	}
	return &SessionInfo{
		URL:    url,
		Title:  title,
		Active: true,
	}, nil
}

// Ping verifies the browser is responsive.
func (b *Browser) Ping() error {
	_, err := b.Title()
	return err
}
