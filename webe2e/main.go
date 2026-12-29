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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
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

	// Service Worker の notificationclick がチャンネルとメッセージを
	// 既存ウィンドウへ postMessage することを、実際の sw.js を評価して確認する。
	// CSP の下でも動くよう、eval ではなく同オリジンの script タグで
	// /sw.js を読み込み、window 上でイベントを模擬する。
	var swClick map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			window.__swPosted = [];
			window.__swError = null;
			window.__swLoaded = false;
			window.__swDone = false;
			window.clients = {
				matchAll: () => Promise.resolve([{
					focus: () => Promise.resolve(),
					postMessage: (msg) => window.__swPosted.push(msg),
				}]),
				openWindow: () => Promise.resolve(null),
			};
			window.registration = {
				showNotification: () => Promise.resolve(),
				getNotifications: () => Promise.resolve([]),
				claim: () => Promise.resolve(),
			};
			const script = document.createElement('script');
			script.src = '/sw.js';
			script.onload = () => { window.__swLoaded = true; };
			script.onerror = () => {
				window.__swError = 'failed to load /sw.js';
				window.__swLoaded = true;
			};
			document.head.appendChild(script);
			return true;
		})()`, nil),
		chromedp.Poll(`window.__swLoaded === true`, nil),
		chromedp.Evaluate(`(() => {
			const ev = new Event('notificationclick');
			ev.notification = { close() {}, data: { url: '/?c=chan1&m=42' } };
			let waited = null;
			ev.waitUntil = (p) => { waited = p; };
			try {
				window.dispatchEvent(ev);
			} catch (e) {
				window.__swError = String(e);
				window.__swDone = true;
				return true;
			}
			Promise.resolve(waited).then(
				() => { window.__swDone = true; },
				(e) => {
					window.__swError = String(e);
					window.__swDone = true;
				},
			);
			return true;
		})()`, nil),
		chromedp.Poll(`window.__swDone === true`, nil),
		chromedp.Evaluate(`(() => ({
			posted: window.__swPosted,
			error: window.__swError || null,
		}))()`, &swClick),
	)
	swOK := err == nil && swClick["error"] == nil
	if posted, ok := swClick["posted"].([]any); ok && len(posted) == 1 {
		msg, _ := posted[0].(map[string]any)
		swOK = swOK && msg["type"] == "navigate" &&
			msg["channel"] == "chan1" && msg["message"] == "42"
	} else {
		swOK = false
	}
	check(
		"Service Worker の通知クリックが message を既存ウィンドウへ通知する",
		swOK,
		fmt.Sprintf("err=%v state=%v", err, swClick),
	)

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

	// 文字列セレクトメニュー (type 3): 描画、単一選択の即時送信、複数選択の送信と
	// 二重送信防止を、fetch を差し替えて確認する。
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			window.__interactions = [];
			window.__origFetch = window.fetch;
			window.fetch = async (url, opts) => {
				window.__interactions.push({ url: String(url), method: (opts && opts.method) || 'GET', body: opts && opts.body });
				return new Response(JSON.stringify({ ok: true }), {
					status: 200,
					headers: { 'Content-Type': 'application/json' },
				});
			};
			const host = document.createElement('div');
			host.id = 'selectTestHost';
			document.body.appendChild(host);
			const components = [
				{ type: 1, components: [{ type: 3, custom_id: 'v', placeholder: 'Choose one', min_values: 1, max_values: 1,
					options: [
						{ label: 'Zero', value: '0', description: 'first' },
						{ label: 'One', value: '1' },
					] }] },
				{ type: 1, components: [{ type: 3, custom_id: 'multi', placeholder: 'Choose many', min_values: 1, max_values: 2,
					options: [
						{ label: 'Alpha', value: 'a', description: 'A desc' },
						{ label: 'Beta', value: 'b' },
						{ label: 'Gamma', value: 'c' },
					] }] },
			];
			host.appendChild(renderMessage({
				id: 424242, username: 'bot', content: 'pick', embeds: '[]',
				components: JSON.stringify(components), created_at: 1700000000,
			}));
			return true;
		})()`, nil),
		chromedp.WaitVisible("#selectTestHost select", chromedp.ByQuery),
	)
	var beforeState map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const host = document.getElementById('selectTestHost');
			const single = host.querySelector('select[data-custom-id="v"]');
			const multi = host.querySelector('select[data-custom-id="multi"]');
			const multiSubmit = host.querySelector('.component-select-wrap[data-select-wrap="multi"] .component-select-submit');
			const before = {
				singleOptions: Array.from(single.options).map((o) => o.textContent),
				singlePlaceholder: single.options[0].textContent,
				singleLabel: single.getAttribute('aria-label'),
				multiOptions: Array.from(multi.options).map((o) => o.textContent),
				multiPlaceholder: multi.closest('.component-select-wrap').querySelector('.component-select-placeholder').textContent,
				multiSubmitDisabled: multiSubmit.disabled,
			};
			single.value = '0';
			single.dispatchEvent(new Event('change', { bubbles: true }));
			return before;
		})()`, &beforeState),
		chromedp.Sleep(200*time.Millisecond),
	)
	var afterSingle map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const host = document.getElementById('selectTestHost');
			return {
				singleCount: window.__interactions.length,
				singleDisabledAfter: host.querySelector('select[data-custom-id="v"]').disabled,
			};
		})()`, &afterSingle),
	)
	var multiClick map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const host = document.getElementById('selectTestHost');
			const multi = host.querySelector('select[data-custom-id="multi"]');
			const multiSubmit = host.querySelector('.component-select-wrap[data-select-wrap="multi"] .component-select-submit');
			multi.options[0].selected = true;
			multi.options[1].selected = true;
			multi.options[2].selected = true;
			multi.dispatchEvent(new Event('change', { bubbles: true }));
			const multipliedDisabled = multiSubmit.disabled;
			multi.options[2].selected = false;
			multi.dispatchEvent(new Event('change', { bubbles: true }));
			const multiReadyDisabled = multiSubmit.disabled;
			multiSubmit.click();
			multiSubmit.click();
			return { multipliedDisabled, multiReadyDisabled };
		})()`, &multiClick),
		chromedp.Sleep(200*time.Millisecond),
	)
	var finalState map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => ({
			interactions: window.__interactions.map((i) => ({ url: i.url, method: i.method, body: JSON.parse(i.body) })),
			multiDisabledAfter: document.querySelector('.component-select-wrap[data-select-wrap="multi"] .component-select-submit').disabled,
		}))()`, &finalState),
	)
	stateJSON, _ := json.Marshal(map[string]any{
		"before": beforeState, "afterSingle": afterSingle, "multiClick": multiClick, "final": finalState,
	})
	ok := err == nil &&
		afterSingle["singleCount"] == float64(1) &&
		afterSingle["singleDisabledAfter"] == true &&
		finalState["multiDisabledAfter"] == true
	interactions, _ := finalState["interactions"].([]any)
	ok = ok && len(interactions) == 2
	if len(interactions) == 2 {
		first, _ := interactions[0].(map[string]any)
		second, _ := interactions[1].(map[string]any)
		fb, _ := first["body"].(map[string]any)
		sb, _ := second["body"].(map[string]any)
		ok = ok && first["url"] == "/api/messages/424242/interact" &&
			first["method"] == "POST" && fb["custom_id"] == "v" &&
			fmt.Sprint(fb["values"]) == "[0]" &&
			second["url"] == "/api/messages/424242/interact" &&
			sb["custom_id"] == "multi" &&
			fmt.Sprint(sb["values"]) == "[a b]"
	}
	ok = ok && beforeState["singleLabel"] == "Choose one" &&
		beforeState["singlePlaceholder"] == "Choose one" &&
		beforeState["multiPlaceholder"] == "Choose many" &&
		beforeState["multiSubmitDisabled"] == true &&
		multiClick["multipliedDisabled"] == true &&
		multiClick["multiReadyDisabled"] == false
	check("文字列セレクトメニューが描画され、単一/複数選択が送信される", ok, string(stateJSON))
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(() => {
		const host = document.getElementById('selectTestHost');
		if (host) host.remove();
		if (window.__origFetch) window.fetch = window.__origFetch;
	})()`, nil))

	// メッセージ/チャンネルのメニュー操作と分割バー。fetch を差し替えて
	// リクエスト内容と画面状態の即時反映を確認する。
	var mailSetup map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			window.__mailActions = [];
			window.__realFetch = window.fetch;
			window.confirm = () => true;
			window.fetch = async (url, opts) => {
				const u = String(url);
				const method = (opts && opts.method) || 'GET';
				const json = (body) => new Response(JSON.stringify(body), {
					status: 200,
					headers: { 'Content-Type': 'application/json' },
				});
				if (method === 'POST' && /\/api\/channels\/[^/]+\/archive$/.test(u)) {
					window.__mailActions.push({ url: u, method });
					return json({ deleted: 1 });
				}
				if (u.indexOf('/api/messages/') === 0) {
					window.__mailActions.push({ url: u, method });
					return json({ ok: true });
				}
				return window.__realFetch(url, opts);
			};
			state.current = state.channels[0] && state.channels[0].id;
			state.selectedId = null;
			state.detailOpen = false;
			state.messages = [
				{ id: 9001, channel_id: state.current, token_id: 'wh', username: 'u', content: 'one',
					embeds: '[]', components: '[]', created_at: 300, read_at: 10, unread: false, awaiting: false },
				{ id: 9002, channel_id: state.current, token_id: 'wh', username: 'u', content: 'two',
					embeds: '[]', components: '[]', created_at: 200, read_at: 0, unread: true, awaiting: false },
			];
			if (state.channels[0]) state.channels[0].unread_count = 1;
			sortMessages();
			renderMessageList();
			renderChannelList();
			const row = document.querySelector('.mail-row[data-id="9001"]');
			const r = row.getBoundingClientRect();
			row.dispatchEvent(new MouseEvent('contextmenu', {
				bubbles: true, cancelable: true, clientX: r.left + 10, clientY: r.top + 10,
			}));
			const menu = document.getElementById('messageContextMenu');
			return {
				visible: !menu.classList.contains('hidden'),
				items: Array.from(menu.querySelectorAll('.ctx-item')).map((b) => b.dataset.action),
			};
		})()`, &mailSetup),
	)
	check(
		"メッセージ右クリックメニューが開く",
		err == nil && mailSetup["visible"] == true && fmt.Sprint(mailSetup["items"]) == "[read unread delete]",
		fmt.Sprintf("err=%v setup=%v", err, mailSetup),
	)

	var mailAfterUnread map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`document.querySelector('#messageContextMenu [data-action="unread"]').click()`, nil),
		chromedp.Sleep(150*time.Millisecond),
		chromedp.Evaluate(`(() => {
			const m = state.messages.find((x) => String(x.id) === '9001');
			const ch = state.channels[0];
			return {
				firstId: state.messages[0] && String(state.messages[0].id),
				unread: !!(m && m.unread),
				count: ch && ch.unread_count,
				actions: window.__mailActions.slice(),
			};
		})()`, &mailAfterUnread),
	)
	mailUnreadOK := err == nil && mailAfterUnread["unread"] == true && mailAfterUnread["count"] == float64(2)
	if acts, ok := mailAfterUnread["actions"].([]any); ok && len(acts) > 0 {
		a, _ := acts[0].(map[string]any)
		mailUnreadOK = mailUnreadOK && a["url"] == "/api/messages/9001/unread" && a["method"] == "POST"
	} else {
		mailUnreadOK = false
	}
	check("メッセージを未読にすると一覧とバッジが即時更新される", mailUnreadOK, fmt.Sprint(mailAfterUnread))

	var keyboardMenu map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const row = document.querySelector('.mail-row[data-id="9002"]');
			row.focus();
			row.dispatchEvent(new KeyboardEvent('keydown', { key: 'F10', shiftKey: true, bubbles: true, cancelable: true }));
			const menu = document.getElementById('messageContextMenu');
			const opened = !menu.classList.contains('hidden');
			document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
			return { opened, closed: menu.classList.contains('hidden') };
		})()`, &keyboardMenu),
	)
	check(
		"メッセージメニューをキーボードで開き Esc で閉じられる",
		err == nil && keyboardMenu["opened"] == true && keyboardMenu["closed"] == true,
		fmt.Sprintf("err=%v state=%v", err, keyboardMenu),
	)

	var mailAfterDelete map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const row = document.querySelector('.mail-row[data-id="9002"]');
			const r = row.getBoundingClientRect();
			row.dispatchEvent(new MouseEvent('contextmenu', {
				bubbles: true, cancelable: true, clientX: r.left + 10, clientY: r.top + 10,
			}));
			document.querySelector('#messageContextMenu [data-action="delete"]').click();
			return true;
		})()`, nil),
		chromedp.Sleep(200*time.Millisecond),
		chromedp.Evaluate(`(() => ({
			ids: state.messages.map((m) => String(m.id)),
			actions: window.__mailActions.slice(),
		}))()`, &mailAfterDelete),
	)
	mailDeleteOK := err == nil && fmt.Sprint(mailAfterDelete["ids"]) == "[9001]"
	if acts, ok := mailAfterDelete["actions"].([]any); ok && len(acts) > 0 {
		a, _ := acts[len(acts)-1].(map[string]any)
		mailDeleteOK = mailDeleteOK && a["url"] == "/api/messages/9002" && a["method"] == "DELETE"
	} else {
		mailDeleteOK = false
	}
	check("メッセージ削除で確認後に DELETE され一覧から消える", mailDeleteOK, fmt.Sprint(mailAfterDelete))

	var archiveState map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const el = document.querySelector('.channel-item[data-id="' + state.current + '"]');
			window.__archiveExpected = '/api/channels/' + state.current + '/archive';
			openChannelMenu(el, 20, 20);
			const menu = document.getElementById('channelContextMenu');
			const item = menu.querySelector('[data-action="archive-read"]');
			const exists = !!item && !menu.classList.contains('hidden');
			window.__archiveExists = exists;
			if (item) item.click();
			return { exists };
		})()`, &archiveState),
		chromedp.Sleep(300*time.Millisecond),
		chromedp.Evaluate(`(() => ({
			exists: !!window.__archiveExists,
			expected: window.__archiveExpected || '',
			actions: window.__mailActions.slice(),
			toast: document.getElementById('toast').textContent,
		}))()`, &archiveState),
	)
	archiveOK := err == nil && archiveState["exists"] == true
	if acts, ok := archiveState["actions"].([]any); ok {
		found := false
		for _, raw := range acts {
			a, _ := raw.(map[string]any)
			if a["method"] == "POST" && fmt.Sprint(a["url"]) == fmt.Sprint(archiveState["expected"]) {
				found = true
			}
		}
		archiveOK = archiveOK && found
	} else {
		archiveOK = false
	}
	check("チャンネルメニューから既読を一括削除できる", archiveOK, fmt.Sprint(archiveState))

	var splitterState map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			try { localStorage.removeItem('mailboxSplitPercent'); } catch (_) {}
			applyMailboxSplit(50, true);
			const sep = document.getElementById('mailboxSplitter');
			const visible = getComputedStyle(sep).display !== 'none';
			sep.focus();
			sep.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }));
			const afterKey = Number(sep.getAttribute('aria-valuenow'));
			sep.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, cancelable: true }));
			const afterReset = Number(sep.getAttribute('aria-valuenow'));
			return {
				visible, afterKey, afterReset,
				stored: (() => { try { return localStorage.getItem('mailboxSplitPercent'); } catch (_) { return null; } })(),
				role: sep.getAttribute('role'),
			};
		})()`, &splitterState),
	)
	check(
		"分割バーが表示されキーボード調整とダブルクリックで既定に戻る",
		err == nil && splitterState["visible"] == true && splitterState["afterKey"] == float64(55) &&
			splitterState["afterReset"] == float64(50) && splitterState["stored"] == "50" &&
			splitterState["role"] == "separator",
		fmt.Sprintf("err=%v state=%v", err, splitterState),
	)
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(() => {
		if (window.__realFetch) window.fetch = window.__realFetch;
	})()`, nil))

	// ?c=<channel>&m=<message> で初期表示時に該当メッセージが選択される。
	// init() は async なので、完了フラグを Poll で待ってから同期評価で結果を読む。
	var urlNav map[string]any
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`(() => {
			const realFetch = window.fetch;
			window.__urlRealFetch = realFetch;
			const json = (body) => new Response(JSON.stringify(body), {
				status: 200,
				headers: { 'Content-Type': 'application/json' },
			});
			window.fetch = async (url, opts) => {
				const u = String(url);
				if (u === '/api/channels') {
					return json([{
						id: 'chan-url', name: 'url-notice', topic: '', position: 0,
						group_id: '', notify: true, sound: true, badge: true,
						created_at: 1, unread_count: 0, awaiting_count: 0,
					}]);
				}
				if (u === '/api/groups') return json([]);
				if (u === '/api/channels/chan-url/messages?limit=500') {
					return json([
						{ id: 1, channel_id: 'chan-url', token_id: 'wh', username: 'u',
							content: 'url first', embeds: '[]', components: '[]',
							created_at: 100, read_at: 10, unread: false, awaiting: false },
						{ id: 2, channel_id: 'chan-url', token_id: 'wh', username: 'u',
							content: 'url target', embeds: '[]', components: '[]',
							created_at: 200, read_at: 10, unread: false, awaiting: false },
					]);
				}
				if (u.endsWith('/dismiss')) return json({ ok: true });
				return realFetch(url, opts);
			};
			window.__urlInitDone = false;
			window.__urlErr = null;
			disconnectSSE();
			history.replaceState(null, '', '/?c=chan-url&m=2');
			init()
				.then(() => { window.__urlInitDone = true; })
				.catch((e) => {
					window.__urlErr = String(e);
					window.__urlInitDone = true;
				});
			return true;
		})()`, nil),
		chromedp.Poll(`window.__urlInitDone === true`, nil),
		chromedp.Evaluate(`(() => {
			const detail = document.getElementById('messageDetail');
			return {
				current: state.current,
				selected: state.selectedId == null ? null : String(state.selectedId),
				detailOpen: state.detailOpen,
				detailText: detail ? detail.textContent : '',
				search: location.search,
				error: window.__urlErr || null,
			};
		})()`, &urlNav),
	)
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(() => {
		if (window.__urlRealFetch) window.fetch = window.__urlRealFetch;
		disconnectSSE();
		return true;
	})()`, nil))
	urlOK := err == nil &&
		urlNav["current"] == "chan-url" &&
		urlNav["selected"] == "2" &&
		urlNav["detailOpen"] == true &&
		strings.Contains(fmt.Sprint(urlNav["detailText"]), "url target")
	check(
		"?c=&m= のURLで該当メッセージが選択表示される",
		urlOK,
		fmt.Sprintf("err=%v state=%v", err, urlNav),
	)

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
