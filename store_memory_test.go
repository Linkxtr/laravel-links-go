package links_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	links "github.com/Linkxtr/laravel-links-go"
)

func TestMemoryLinkCache(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := links.NewMemoryLinkCache()
	tenant := "acme"
	key := links.BuildCacheKey("laravel-links:slug:", "launch", &tenant)
	if key != "laravel-links:slug:acme:launch" {
		t.Fatalf("unexpected cache key: %q", key)
	}
	if plain := links.BuildCacheKey("laravel-links:slug:", "launch", nil); plain != "laravel-links:slug:launch" {
		t.Fatalf("unexpected plain cache key: %q", plain)
	}

	entry := links.CachedLink{
		ID:             1,
		UUID:           "uuid-1",
		Slug:           "launch",
		DestinationURL: "https://example.com",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
	}
	if err := cache.Put(ctx, key, entry, time.Minute); err != nil {
		t.Fatal(err)
	}

	got, ok, err := cache.Get(ctx, key)
	if err != nil || !ok || got.Slug != "launch" {
		t.Fatalf("cache.Get = %+v, ok=%v, err=%v", got, ok, err)
	}

	if err := cache.Forget(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Get(ctx, key); ok {
		t.Fatal("expected cache miss after Forget")
	}

	// Expired TTL
	if err := cache.Put(ctx, key, entry, time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if _, ok, _ := cache.Get(ctx, key); ok {
		t.Fatal("expected expired entry to miss")
	}
}

func TestMemoryStoreCRUDAndAnalytics(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := links.NewMemoryStore()
	tenant := "acme"
	ownerType := "App\\Models\\User"
	ownerID := "42"

	camp := &links.LinkCampaign{
		Name:      "Spring 2026",
		Slug:      "spring-2026",
		TenantID:  &tenant,
		OwnerType: &ownerType,
		OwnerID:   &ownerID,
		IsActive:  true,
	}
	if err := store.CreateCampaign(ctx, camp); err != nil {
		t.Fatalf("CreateCampaign: %v", err)
	}
	if camp.ID == 0 || camp.UUID == "" {
		t.Fatalf("expected ID and UUID populated, got %+v", camp)
	}

	activePixel := &links.LinkPixel{
		Name:     "Meta",
		TenantID: &tenant,
		Provider: links.PixelProviderMeta,
		PixelID:  "12345",
		IsActive: true,
	}
	inactivePixel := &links.LinkPixel{
		Name:     "Disabled TikTok",
		TenantID: &tenant,
		Provider: links.PixelProviderTikTok,
		PixelID:  "99999",
		IsActive: false,
	}
	if err := store.CreatePixel(ctx, activePixel); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePixel(ctx, inactivePixel); err != nil {
		t.Fatal(err)
	}

	link1 := &links.Link{
		TenantID:       &tenant,
		OwnerType:      &ownerType,
		OwnerID:        &ownerID,
		CampaignID:     &camp.ID,
		Slug:           "offer",
		DestinationURL: "https://example.com/offer",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect301,
	}
	if err := store.CreateLink(ctx, link1, []int64{activePixel.ID, inactivePixel.ID}); err != nil {
		t.Fatal(err)
	}

	// Duplicate slug fails
	dup := &links.Link{
		TenantID:       &tenant,
		Slug:           "offer",
		DestinationURL: "https://example.com/dup",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
	}
	if err := store.CreateLink(ctx, dup, nil); !errors.Is(err, links.ErrDuplicateSlug) {
		t.Fatalf("expected ErrDuplicateSlug, got %v", err)
	}

	// Tenant isolation
	otherTenant := "other"
	if _, err := store.FindLinkBySlug(ctx, "offer", &otherTenant); !errors.Is(err, links.ErrLinkNotFound) {
		t.Fatalf("expected ErrLinkNotFound for wrong tenant, got %v", err)
	}

	found, err := store.FindLinkBySlug(ctx, "offer", &tenant)
	if err != nil {
		t.Fatalf("FindLinkBySlug: %v", err)
	}
	// Only active pixels loaded onto Link/CachedLink.
	if len(found.Pixels) != 1 || found.Pixels[0].ID != activePixel.ID {
		t.Fatalf("expected 1 active pixel, got %+v", found.Pixels)
	}

	// Record clicks across two days, two countries, null country, bot vs human, QR scan.
	day1 := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 5, 2, 11, 0, 0, 0, time.UTC)
	us := "US"

	clicks := []links.LinkClick{
		{LinkID: link1.ID, CampaignID: &camp.ID, TenantID: &tenant, IPHash: "h1", CountryCode: &us, DeviceType: links.DeviceMobile, IsQRScan: true, CreatedAt: day1},
		{LinkID: link1.ID, CampaignID: &camp.ID, TenantID: &tenant, IPHash: "h1", CountryCode: &us, DeviceType: links.DeviceMobile, IsQRScan: false, CreatedAt: day1},
		{LinkID: link1.ID, CampaignID: &camp.ID, TenantID: &tenant, IPHash: "h2", CountryCode: nil, DeviceType: links.DeviceBot, IsRobot: true, CreatedAt: day2},
	}
	for i := range clicks {
		if err := store.RecordClick(ctx, &clicks[i]); err != nil {
			t.Fatalf("RecordClick %d: %v", i, err)
		}
	}

	updated, err := store.FindLinkByID(ctx, link1.ID, &tenant)
	if err != nil || updated.ClicksCount != 3 {
		t.Fatalf("expected clicks_count=3, got %+v err=%v", updated, err)
	}

	daily, err := store.ClicksPerDay(ctx, links.AnalyticsFilter{LinkID: &link1.ID, TenantID: &tenant})
	if err != nil || len(daily) != 2 {
		t.Fatalf("ClicksPerDay = %+v, err=%v", daily, err)
	}
	if daily[0].Date != "2026-05-01" || daily[0].TotalClicks != 2 || daily[0].UniqueVisitors != 1 || daily[0].QRScans != 1 {
		t.Fatalf("unexpected day1 point: %+v", daily[0])
	}
	if daily[1].Date != "2026-05-02" || daily[1].TotalClicks != 1 || daily[1].UniqueVisitors != 1 || daily[1].QRScans != 0 {
		t.Fatalf("unexpected day2 point: %+v", daily[1])
	}

	matrix, err := store.CountryByLinkMatrix(ctx, links.AnalyticsFilter{TenantID: &tenant})
	if err != nil || len(matrix) != 2 {
		t.Fatalf("CountryByLinkMatrix = %+v, err=%v", matrix, err)
	}
	if matrix[0].CountryCode != "US" || matrix[0].TotalClicks != 2 || matrix[0].UniqueVisitors != 1 {
		t.Fatalf("unexpected matrix[0]: %+v", matrix[0])
	}
	if matrix[1].CountryCode != "UNKNOWN" || matrix[1].TotalClicks != 1 {
		t.Fatalf("unexpected matrix[1]: %+v", matrix[1])
	}

	funnels, err := store.CampaignFunnelComparison(ctx, links.AnalyticsFilter{TenantID: &tenant})
	if err != nil || len(funnels) != 1 {
		t.Fatalf("CampaignFunnelComparison = %+v, err=%v", funnels, err)
	}
	f := funnels[0]
	if f.TotalLinks != 1 || f.TotalClicks != 3 || f.UniqueVisitors != 2 || f.QRScans != 1 || f.HumanClicks != 2 || f.BotClicks != 1 {
		t.Fatalf("unexpected campaign funnel: %+v", f)
	}

	// Soft delete excludes link
	if err := store.DeleteLink(ctx, link1.ID, &tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FindLinkBySlug(ctx, "offer", &tenant); !errors.Is(err, links.ErrLinkNotFound) {
		t.Fatalf("expected ErrLinkNotFound after soft delete, got %v", err)
	}
}

func TestMemoryStoreConcurrentRecordClick(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := links.NewMemoryStore()
	l := &links.Link{
		Slug:           "race",
		DestinationURL: "https://example.com",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
	}
	if err := store.CreateLink(ctx, l, nil); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_ = store.RecordClick(ctx, &links.LinkClick{
				LinkID:     l.ID,
				IPHash:     "hash",
				DeviceType: links.DeviceDesktop,
				CreatedAt:  time.Now().UTC(),
			})
		}(i)
	}
	wg.Wait()

	got, err := store.FindLinkByID(ctx, l.ID, nil)
	if err != nil || got.ClicksCount != 32 {
		t.Fatalf("expected clicks_count=32, got %d (err=%v)", got.ClicksCount, err)
	}
}
