// Command webe2e は、ヘッドレス Chrome で noticord の Web UI を実際に
// 開き、描画されることを確かめるスモークテストです。
//
// ログイン画面もアプリ画面も、初期状態では hidden で、JavaScript の
// init() が /api/me の結果を見てどちらかを表示します。そのため
// JavaScript が途中で死ぬと「背景色だけ出て中身が描画されない」状態に
// なります。このテストは、その状態を検出するためにあります。
//
// 使い方: webe2e/run.sh から起動します。環境変数 WEBE2E_BASE_URL で
// 接続先を上書きできます。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

var failures int

func check(name string, ok bool, detail string) {
	if ok {
		fmt.Printf("PASS %s\n", name)
	} else {
		failures++
		fmt.Printf("FAIL %s: %s\n", name, detail)
	}
}

// startBrowser launches headless Chrome and waits until it accepts
// commands. CI runners occasionally fail to bring Chrome up at all
// ("websocket url timeout reached"), and one failed start used to fail
// every check through the shared deadline. Startup therefore gets its
// own short timeout and a fresh allocator per attempt, up to 3 tries.
// disable-dev-shm-usage matters on hosted runners, whose /dev/shm is
// small enough to stall renderer startup.
func startBrowser() (context.Context, context.CancelFunc, error) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.Headless,
		chromedp.DisableGPU,
		chromedp.Flag("disable-dev-shm-usage", true),
	)
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
		ctx, cancelCtx := chromedp.NewContext(allocCtx)
		// The startup probe must run on ctx itself: chromedp treats the
		// context of the first Run as the browser's owner, so probing on
		// a derived context and canceling it kills the browser at once.
		// Enforce the startup deadline from outside instead.
		done := make(chan error, 1)
		go func() { done <- chromedp.Run(ctx) }()
		select {
		case err := <-done:
			if err == nil {
				cancel := func() {
					cancelCtx()
					cancelAlloc()
				}
				return ctx, cancel, nil
			}
			lastErr = err
		case <-time.After(30 * time.Second):
			lastErr = errors.New("browser start timed out")
		}
		fmt.Printf("browser start attempt %d/3 failed: %v\n", attempt, lastErr)
		cancelCtx()
		cancelAlloc()
	}
	return nil, nil, lastErr
}

func main() {
	base := os.Getenv("WEBE2E_BASE_URL")
	if base == "" {
		base = "http://127.0.0.1:18098"
	}

	browserCtx, cancelBrowser, err := startBrowser()
	if err != nil {
		check("ブラウザが起動する", false, fmt.Sprint(err))
		fmt.Printf("WEB E2E FAIL (%d 件)\n", failures)
		os.Exit(1)
	}
	defer cancelBrowser()
	ctx, cancelTimeout := context.WithTimeout(browserCtx, 120*time.Second)
	defer cancelTimeout()

	var mu sync.Mutex
	var exceptions []string
	chromedp.ListenTarget(ctx, func(ev interface{}) {
		e, ok := ev.(*runtime.EventExceptionThrown)
		if !ok {
			return
		}
		detail := e.ExceptionDetails.Text
		if e.ExceptionDetails.Exception != nil && e.ExceptionDetails.Exception.Description != "" {
			detail = e.ExceptionDetails.Exception.Description
		}
		mu.Lock()
		exceptions = append(exceptions, detail)
		mu.Unlock()
	})

	err = chromedp.Run(ctx,
		chromedp.Navigate(base+"/"),
		chromedp.WaitVisible("#loginScreen", chromedp.ByID),
		chromedp.WaitVisible("#loginUsername", chromedp.ByID),
	)
	check("ログイン画面が描画される", err == nil, fmt.Sprint(err))

	// ログインしてアプリ画面へ進む（モーダルの送信にはセッションが要る）。
	err = chromedp.Run(ctx,
		chromedp.SendKeys("#loginUsername", "webe2e-owner", chromedp.ByQuery),
		chromedp.SendKeys("#password", "webe2e-password", chromedp.ByQuery),
		chromedp.Click("#loginBtn", chromedp.ByQuery),
		chromedp.WaitVisible("#app", chromedp.ByID),
	)
	check("ログインしてアプリ画面が表示される", err == nil, fmt.Sprint(err))

	// モーダルの描画: 定義を渡して開き、入力して送信するところまで確認する。
	// interaction は存在しない ID なのでサーバーはエラーを返し、画面には
	// エラー文が出る（正常系の配送はサーバー側の統合テストで確認済み）。
	var modalErr string
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`openInteractionModal({interaction_id: '1000000000000000001', modal: {custom_id: 'm1', title: '質問を返す', components: [{type: 1, components: [{type: 4, custom_id: 'answer', label: '質問', style: 1, required: true, max_length: 100}]}]}})`, nil),
		chromedp.WaitVisible("#interactionModal", chromedp.ByID),
		chromedp.WaitVisible("#interactionModalFields input", chromedp.ByQuery),
		chromedp.SendKeys("#interactionModalFields input", "テスト回答", chromedp.ByQuery),
		chromedp.Click("#interactionModalSubmit", chromedp.ByID),
		chromedp.Sleep(1500*time.Millisecond),
		chromedp.Text("#interactionModalError", &modalErr, chromedp.ByID),
	)
	check("モーダルが描画され、送信エラーが表示される", err == nil && modalErr != "", fmt.Sprintf("err=%v text=%q", err, modalErr))

	mu.Lock()
	exc := append([]string(nil), exceptions...)
	mu.Unlock()
	check("未捕捉の JavaScript 例外がない", len(exc) == 0, fmt.Sprintf("%v", exc))

	if failures > 0 {
		fmt.Printf("WEB E2E FAIL (%d 件)\n", failures)
		os.Exit(1)
	}
	fmt.Println("WEB E2E PASS")
}
