package ui

// 封面缓存的「零体验」内存约定：
//   - 小图（<= coverMaxSide）走 DecodeBitmap，保留编码字节，首帧后能释放 CPU 像素；
//   - 大图仍走 DecodeBitmapScaled，保持今天的缩放结果，但不可释放；
//   - 释放只在位图留够 coverReleaseAfter 之后发生，避免逼渲染器在首帧同步重解；
//   - 下载/解码并发有上界，排队不改变最终结果。

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoverCacheSmallCoverIsReleasable(t *testing.T) {
	data := testPNG(t, 240, 240)
	cc := newCoverCache(func(ctx context.Context, url string) ([]byte, error) {
		return data, nil
	}, func(fn func()) { fn() })

	url := "https://example.invalid/small.png"
	cc.load(context.Background(), url)

	cc.mu.Lock()
	entry := cc.bitmaps[url]
	cc.mu.Unlock()
	if entry == nil {
		t.Fatal("封面未写入缓存")
	}
	if !entry.releasable {
		t.Fatal("240px 封面走 DecodeBitmap，应可释放 CPU 像素")
	}
	w, h := entry.bitmap.Size()
	if w != 240 || h != 240 {
		t.Fatalf("小图不应被缩放：%dx%d", w, h)
	}
}

func TestCoverCacheOversizeCoverStaysScaledAndUnreleasable(t *testing.T) {
	data := testPNG(t, 600, 400)
	cc := newCoverCache(func(ctx context.Context, url string) ([]byte, error) {
		return data, nil
	}, func(fn func()) { fn() })

	url := "https://example.invalid/big.png"
	cc.load(context.Background(), url)

	cc.mu.Lock()
	entry := cc.bitmaps[url]
	cc.mu.Unlock()
	if entry == nil {
		t.Fatal("封面未写入缓存")
	}
	if entry.releasable {
		t.Fatal("超过 coverMaxSide 的图走 DecodeBitmapScaled，不应标记为可释放")
	}
	w, h := entry.bitmap.Size()
	if w > coverMaxSide || h > coverMaxSide {
		t.Fatalf("大图应缩放到 %dpx 内：%dx%d", coverMaxSide, w, h)
	}
}

func TestCoverCacheReleaseReadyWaitsThenKeepsCache(t *testing.T) {
	var calls int32
	data := testPNG(t, 240, 240)
	cc := newCoverCache(func(ctx context.Context, url string) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		return data, nil
	}, func(fn func()) { fn() })

	url := "https://example.invalid/release.png"
	cc.load(context.Background(), url)

	cc.mu.Lock()
	entry := cc.bitmaps[url]
	cc.mu.Unlock()
	if entry == nil {
		t.Fatal("封面未写入缓存")
	}

	// 刚加载完就释放会让渲染器在首帧同步重解一遍，必须先等一会儿。
	cc.releaseReady()
	if entry.released {
		t.Fatal("未留够 coverReleaseAfter 就释放了 CPU 像素")
	}

	cc.mu.Lock()
	entry.loadedAt = time.Now().Add(-2 * coverReleaseAfter)
	cc.mu.Unlock()
	cc.releaseReady()
	if !entry.released {
		t.Fatal("留够时间后应释放 CPU 像素")
	}

	// 释放的是拷贝，不是缓存条目：仍取得到同一张位图，也不重新下载。
	if got := cc.get(url); got != entry.bitmap {
		t.Fatal("释放后仍应从缓存取到同一张位图")
	}
	cc.request(url)
	time.Sleep(20 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("释放后不应重新下载，实际 %d 次", got)
	}

	// 幂等：重复释放不应改变缓存结果。
	cc.releaseReady()
	if got := cc.get(url); got != entry.bitmap {
		t.Fatal("重复释放后缓存条目不应变化")
	}
}

func TestCoverFetchWorkersBoundConcurrency(t *testing.T) {
	data := testPNG(t, 240, 240)
	var inFlight, peak int32
	cc := newCoverCache(func(ctx context.Context, url string) ([]byte, error) {
		n := atomic.AddInt32(&inFlight, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if n <= old || atomic.CompareAndSwapInt32(&peak, old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		return data, nil
	}, func(fn func()) { fn() })

	const n = 24
	for i := 0; i < n; i++ {
		cc.request(fmt.Sprintf("https://example.invalid/burst-%d.png", i))
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cc.mu.Lock()
		loaded := len(cc.bitmaps)
		cc.mu.Unlock()
		if loaded == n {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cc.mu.Lock()
	loaded := len(cc.bitmaps)
	cc.mu.Unlock()
	if loaded != n {
		t.Fatalf("并发限流后仍应全部加载：%d/%d", loaded, n)
	}
	if got := atomic.LoadInt32(&peak); got > coverFetchWorkers {
		t.Fatalf("并发数超过上限 %d：峰值 %d", coverFetchWorkers, got)
	} else if got < 2 {
		t.Fatalf("并发被串成 %d，信号量可能未生效", got)
	}
}
