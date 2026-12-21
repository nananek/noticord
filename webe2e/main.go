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

func main() {
	base := os.Getenv("WEBE2E_BASE_URL")
	if base == "" {
		base = "http://127.0.0.1:18098"
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.Headless,
		chromedp.DisableGPU,
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	ctx, cancelCtx := chromedp.NewContext(allocCtx)
	defer cancelCtx()
	ctx, cancelTimeout := context.WithTimeout(ctx, 90*time.Second)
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

	err := chromedp.Run(ctx,
		chromedp.Navigate(base+"/"),
		chromedp.WaitVisible("#loginScreen", chromedp.ByID),
		chromedp.WaitVisible("#loginUsername", chromedp.ByID),
	)
	check("ログイン画面が描画される", err == nil, fmt.Sprint(err))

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
