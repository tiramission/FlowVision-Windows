package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 切图时，离开的那张应该变成邻居缓存，而不是被释放后再解码一次。
func TestViewerStepRecyclesLeavingBitmap(t *testing.T) {
	tab := &Tab{Path: `C:\pics`, Name: "pics"}
	a := newPrefetchTestApp(t, tab)
	first := &Item{ID: "1", Name: "a.jpg", Path: `C:\pics\a.jpg`, Kind: "image"}
	second := &Item{ID: "2", Name: "b.jpg", Path: `C:\pics\b.jpg`, Kind: "image"}
	tab.Items = []*Item{first, second}

	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 64)))
	a.viewer = Viewer{
		Open:        true,
		Item:        first,
		Index:       0,
		Bitmap:      bmp,
		BitmapOwned: true,
	}

	a.releaseViewerOwnedBitmap(true)

	if a.viewerPreload[viewerPreloadKey(first)] == nil {
		t.Fatal("the bitmap being left was not recycled into the preload cache")
	}
	if a.viewerPreloadBytes <= 0 {
		t.Fatal("recycled bitmap did not count toward the budget")
	}
}

// 关闭查看器时不回收：缓存马上要清空。
func TestCloseViewerDoesNotRecycle(t *testing.T) {
	tab := &Tab{Path: `C:\pics`, Name: "pics"}
	a := newPrefetchTestApp(t, tab)
	it := &Item{ID: "1", Name: "a.jpg", Path: `C:\pics\a.jpg`, Kind: "image"}
	tab.Items = []*Item{it}
	a.viewer = Viewer{
		Open:        true,
		Item:        it,
		Bitmap:      ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 64))),
		BitmapOwned: true,
	}
	a.releaseViewerOwnedBitmap(false)
	if a.viewerPreload[viewerPreloadKey(it)] != nil {
		t.Fatal("closing the viewer should not recycle into a cache it is about to drop")
	}
}

// 1:1 原图不是预览，不能顶替预览的位置。
func TestRecycleSkipsOriginalScale(t *testing.T) {
	tab := &Tab{Path: `C:\pics`, Name: "pics"}
	a := newPrefetchTestApp(t, tab)
	it := &Item{ID: "1", Name: "a.jpg", Path: `C:\pics\a.jpg`, Kind: "image"}
	tab.Items = []*Item{it}
	a.viewer = Viewer{
		Open:        true,
		Item:        it,
		Bitmap:      ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 64))),
		BitmapOwned: true,
		OneToOne:    true,
	}
	if a.recycleViewerBitmap(a.viewer.Bitmap) {
		t.Fatal("a 1:1 original must not be filed under the preview's key")
	}
}

// 回收要在 Viewer.Item 移动之前：否则旧图会被记到新条目名下。
func TestRecycleUsesTheLeavingItem(t *testing.T) {
	tab := &Tab{Path: `C:\pics`, Name: "pics"}
	a := newPrefetchTestApp(t, tab)
	first := &Item{ID: "1", Name: "a.jpg", Path: `C:\pics\a.jpg`, Kind: "image"}
	second := &Item{ID: "2", Name: "b.jpg", Path: `C:\pics\b.jpg`, Kind: "image"}
	tab.Items = []*Item{first, second}
	a.viewer = Viewer{
		Open:        true,
		Item:        first,
		Bitmap:      ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 64))),
		BitmapOwned: true,
	}
	// 模拟 viewerStep 的顺序：先回收，再移动 Item。
	a.releaseViewerOwnedBitmap(true)
	a.viewer.Item = second

	if a.viewerPreload[viewerPreloadKey(first)] == nil {
		t.Fatal("the leaving picture was not cached under its own key")
	}
	if a.viewerPreload[viewerPreloadKey(second)] != nil {
		t.Fatal("the leaving picture was filed under the incoming item")
	}
}
