package sqlds

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data/sqlutil"
)

// noopDriver returns a real *sql.DB (via sql.OpenDB) without any backing
// network connection. Cache-wiring tests can store its output without
// triggering driver activity.
type noopDriver struct{}

func (noopDriver) Settings(_ context.Context, _ backend.DataSourceInstanceSettings) DriverSettings {
	return DriverSettings{}
}
func (noopDriver) Connect(_ context.Context, _ backend.DataSourceInstanceSettings, _ json.RawMessage) (*sql.DB, error) {
	return sql.OpenDB(noopConnector{}), nil
}
func (noopDriver) Converters() []sqlutil.Converter { return nil }
func (noopDriver) Macros() Macros                  { return Macros{} }

type noopConnector struct{}

func (noopConnector) Connect(_ context.Context) (driver.Conn, error) { return nil, nil }
func (noopConnector) Driver() driver.Driver                          { return nil }

// recordingCache is a ConnectionCache impl used to verify that NewConnector
// routes the bootstrap entry into the cache supplied via WithCache.
type recordingCache struct {
	syncMapCache
	stores []string
}

func (c *recordingCache) Store(key string, v CachedConnection) {
	c.stores = append(c.stores, key)
	c.syncMapCache.Store(key, v)
}

func TestNewConnector_DefaultCacheWhenNoOption(t *testing.T) {
	conn, err := NewConnector(context.Background(), noopDriver{}, backend.DataSourceInstanceSettings{UID: "uid"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if conn.cache == nil {
		t.Fatal("expected default cache to be set")
	}
	if _, ok := conn.cache.(*syncMapCache); !ok {
		t.Fatalf("expected *syncMapCache, got %T", conn.cache)
	}
	// Bootstrap entry should be reachable through the default cache.
	if _, ok := conn.cache.Load(defaultKey("uid")); !ok {
		t.Fatal("expected bootstrap entry under default key")
	}
}

func TestNewConnector_WithCacheRoutesBootstrap(t *testing.T) {
	rc := &recordingCache{}
	conn, err := NewConnector(context.Background(), noopDriver{}, backend.DataSourceInstanceSettings{UID: "uid"}, false, WithCache(rc))
	if err != nil {
		t.Fatal(err)
	}
	if conn.cache != rc {
		t.Fatal("Connector did not hold the supplied cache")
	}
	if len(rc.stores) != 1 || rc.stores[0] != defaultKey("uid") {
		t.Fatalf("expected single Store of bootstrap key, got %v", rc.stores)
	}
}

func TestSQLDatasource_ConnectionCacheFactory_Invoked(t *testing.T) {
	rc := &recordingCache{}
	var calls int
	factory := func() ConnectionCache {
		calls++
		return rc
	}
	ds := NewDatasource(noopDriver{})
	ds.ConnectionCacheFactory = factory

	if _, err := ds.NewDatasource(context.Background(), backend.DataSourceInstanceSettings{UID: "uid"}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("factory invoked %d times, want 1", calls)
	}
	if ds.connector.cache != rc {
		t.Fatal("connector did not hold the factory's cache")
	}
}

func TestSQLDatasource_NilFactory_UsesDefault(t *testing.T) {
	ds := NewDatasource(noopDriver{})
	if _, err := ds.NewDatasource(context.Background(), backend.DataSourceInstanceSettings{UID: "uid"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := ds.connector.cache.(*syncMapCache); !ok {
		t.Fatalf("expected default *syncMapCache, got %T", ds.connector.cache)
	}
}

func TestExistingNewConnector_CallSitesUnaffected(t *testing.T) {
	// Existing call sites without options must still compile and run.
	conn, err := NewConnector(context.Background(), noopDriver{}, backend.DataSourceInstanceSettings{UID: "uid"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if conn.cache == nil {
		t.Fatal("default cache expected")
	}
}

// barrierDriver holds every keyed Connect until n callers have arrived, so a
// test can force concurrent cache misses on one key.
type barrierDriver struct {
	noopDriver
	arrive *sync.WaitGroup
	mu     sync.Mutex
	opened []*sql.DB
}

func (d *barrierDriver) Connect(_ context.Context, _ backend.DataSourceInstanceSettings, args json.RawMessage) (*sql.DB, error) {
	db := newLiveTestDB()
	if len(args) == 0 {
		return db, nil
	}
	d.mu.Lock()
	d.opened = append(d.opened, db)
	d.mu.Unlock()
	d.arrive.Done()
	d.arrive.Wait()
	return db, nil
}

func TestConnector_ConcurrentMissesOnOneKeyKeepOnePool(t *testing.T) {
	const n = 3
	ctx := context.Background()
	driver := &barrierDriver{arrive: &sync.WaitGroup{}}
	driver.arrive.Add(n)
	conn, err := NewConnector(ctx, driver, backend.DataSourceInstanceSettings{UID: "uid"}, true)
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	t.Cleanup(conn.Dispose)
	q := &Query{ConnectionArgs: json.RawMessage(`{"grafana-http-headers":{"X-Grafana-User":["alice"]}}`)}

	results := make([]*sql.DB, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, c, err := conn.GetConnectionFromQuery(ctx, q)
			if err != nil {
				t.Errorf("GetConnectionFromQuery: %v", err)
				return
			}
			results[i] = c.DB()
		}(i)
	}
	wg.Wait()

	open := 0
	for _, db := range driver.opened {
		if !dbClosed(db) {
			open++
		}
	}
	if len(driver.opened) != n || open != 1 {
		t.Fatalf("opened %d keyed pools with %d still open, want %d opened and exactly 1 open", len(driver.opened), open, n)
	}
	for i, db := range results {
		if db != results[0] {
			t.Fatalf("caller %d received a different pool from caller 0", i)
		}
	}
}

func TestConnector_ConcurrentReconnectsOnOneKeyKeepOnePool(t *testing.T) {
	const n = 3
	tests := []struct {
		name  string
		cache func(t *testing.T) ConnectionCache
	}{
		{name: "sync map cache", cache: func(*testing.T) ConnectionCache { return NewSyncMapCache() }},
		{name: "idle evicting cache", cache: func(t *testing.T) ConnectionCache {
			c, _ := newTestIdleCache(t, time.Hour)
			return c
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			driver := &barrierDriver{arrive: &sync.WaitGroup{}}
			driver.arrive.Add(1)
			conn, err := NewConnector(ctx, driver, backend.DataSourceInstanceSettings{UID: "uid"}, true, WithCache(tc.cache(t)))
			if err != nil {
				t.Fatalf("NewConnector: %v", err)
			}
			t.Cleanup(conn.Dispose)
			q := &Query{ConnectionArgs: json.RawMessage(`{"grafana-http-headers":{"X-Grafana-User":["alice"]}}`)}
			key, stale, err := conn.GetConnectionFromQuery(ctx, q)
			if err != nil {
				t.Fatalf("GetConnectionFromQuery: %v", err)
			}

			driver.arrive.Add(n)
			results := make([]*sql.DB, n)
			var wg sync.WaitGroup
			for i := 0; i < n; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					db, err := conn.Reconnect(ctx, stale, q, key)
					if err != nil {
						t.Errorf("Reconnect: %v", err)
						return
					}
					results[i] = db
				}(i)
			}
			wg.Wait()

			reopened := driver.opened[1:]
			open := 0
			for _, db := range reopened {
				if !dbClosed(db) {
					open++
				}
			}
			if len(reopened) != n || open != 1 {
				t.Fatalf("reconnects opened %d pools with %d still open, want %d opened and exactly 1 open", len(reopened), open, n)
			}
			for i, db := range results {
				if db != results[0] {
					t.Fatalf("caller %d received a different pool from caller 0", i)
				}
			}
			if dbClosed(results[0]) {
				t.Fatal("the pool every caller received is closed")
			}
			if cached, ok := conn.getDBConnection(key); !ok || cached.db != results[0] {
				t.Fatal("the cache must hold the pool the callers received")
			}
			if !dbClosed(stale.db) {
				t.Fatal("the replaced pool must be closed")
			}
		})
	}
}

// sharedPoolDriver returns one pool for every keyed Connect, as drivers that
// cache their own pools do, and holds callers until n have arrived.
type sharedPoolDriver struct {
	noopDriver
	arrive *sync.WaitGroup
	shared *sql.DB
}

func (d *sharedPoolDriver) Connect(_ context.Context, _ backend.DataSourceInstanceSettings, args json.RawMessage) (*sql.DB, error) {
	if len(args) == 0 {
		return newLiveTestDB(), nil
	}
	d.arrive.Done()
	d.arrive.Wait()
	return d.shared, nil
}

func TestConnector_ConcurrentMissesKeepAPoolTheDriverShares(t *testing.T) {
	const n = 3
	ctx := context.Background()
	driver := &sharedPoolDriver{arrive: &sync.WaitGroup{}, shared: newLiveTestDB()}
	driver.arrive.Add(n)
	conn, err := NewConnector(ctx, driver, backend.DataSourceInstanceSettings{UID: "uid"}, true)
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	t.Cleanup(conn.Dispose)
	q := &Query{ConnectionArgs: json.RawMessage(`{"location":"US"}`)}

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, _, err := conn.GetConnectionFromQuery(ctx, q); err != nil {
				t.Errorf("GetConnectionFromQuery: %v", err)
			}
		})
	}
	wg.Wait()

	if dbClosed(driver.shared) {
		t.Fatal("a caller that lost the race closed the pool the cache holds")
	}
}

func TestConnector_ConcurrentReconnectsKeepAPoolTheDriverShares(t *testing.T) {
	const n = 3
	ctx := context.Background()
	driver := &recordingDriver{}
	conn, err := NewConnector(ctx, driver, backend.DataSourceInstanceSettings{UID: "uid"}, true)
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	t.Cleanup(conn.Dispose)
	q := &Query{ConnectionArgs: json.RawMessage(`{"location":"US"}`)}
	key, stale, err := conn.GetConnectionFromQuery(ctx, q)
	if err != nil {
		t.Fatalf("GetConnectionFromQuery: %v", err)
	}
	shared := &sharedPoolDriver{arrive: &sync.WaitGroup{}, shared: newLiveTestDB()}
	shared.arrive.Add(n)
	conn.driver = shared

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, err := conn.Reconnect(ctx, stale, q, key); err != nil {
				t.Errorf("Reconnect: %v", err)
			}
		})
	}
	wg.Wait()

	if dbClosed(shared.shared) {
		t.Fatal("a reconnect that lost the race closed the pool the cache holds")
	}
}

func TestConnector_ReconnectKeepsThePoolWhenTheDriverReturnsItAgain(t *testing.T) {
	ctx := context.Background()
	driver := &sharedPoolDriver{arrive: &sync.WaitGroup{}, shared: newLiveTestDB()}
	conn, err := NewConnector(ctx, driver, backend.DataSourceInstanceSettings{UID: "uid"}, true)
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	t.Cleanup(conn.Dispose)
	q := &Query{ConnectionArgs: json.RawMessage(`{"location":"US"}`)}
	driver.arrive.Add(1)
	key, first, err := conn.GetConnectionFromQuery(ctx, q)
	if err != nil {
		t.Fatalf("GetConnectionFromQuery: %v", err)
	}

	driver.arrive.Add(1)
	db, err := conn.Reconnect(ctx, first, q, key)
	if err != nil {
		t.Fatalf("Reconnect: %v", err)
	}

	if db != driver.shared || dbClosed(db) {
		t.Fatal("the reconnect must return the open pool the driver returned again")
	}
	if cached, ok := conn.getDBConnection(key); !ok || cached.db != db {
		t.Fatal("the cache must hold the pool the reconnect returned")
	}
}

// recordingDriver records every keyed pool it opens.
type recordingDriver struct {
	noopDriver
	mu     sync.Mutex
	opened []*sql.DB
}

func (d *recordingDriver) Connect(_ context.Context, _ backend.DataSourceInstanceSettings, args json.RawMessage) (*sql.DB, error) {
	db := newLiveTestDB()
	if len(args) > 0 {
		d.mu.Lock()
		d.opened = append(d.opened, db)
		d.mu.Unlock()
	}
	return db, nil
}

func TestConnector_ReconnectReplacesOnlyThePoolItWasGiven(t *testing.T) {
	ctx := context.Background()
	driver := &recordingDriver{}
	conn, err := NewConnector(ctx, driver, backend.DataSourceInstanceSettings{UID: "uid"}, true)
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	t.Cleanup(conn.Dispose)
	q := &Query{ConnectionArgs: json.RawMessage(`{"grafana-http-headers":{"X-Grafana-User":["alice"]}}`)}
	key, first, err := conn.GetConnectionFromQuery(ctx, q)
	if err != nil {
		t.Fatalf("GetConnectionFromQuery: %v", err)
	}

	second, err := conn.Reconnect(ctx, first, q, key)
	if err != nil {
		t.Fatalf("first Reconnect: %v", err)
	}
	if second == first.db || dbClosed(second) || !dbClosed(first.db) {
		t.Fatal("the first retry must replace the cached pool with a fresh open one and close the old one")
	}

	third, err := conn.Reconnect(ctx, CachedConnection{db: second, settings: first.settings}, q, key)
	if err != nil {
		t.Fatalf("second Reconnect: %v", err)
	}
	if third == second || dbClosed(third) || !dbClosed(second) {
		t.Fatal("a later retry must replace the pool its previous retry opened")
	}

	late, err := conn.Reconnect(ctx, first, q, key)
	if err != nil {
		t.Fatalf("late Reconnect: %v", err)
	}
	if late != third || dbClosed(third) {
		t.Fatal("a caller holding a replaced pool must get the cached pool")
	}
	if got := len(driver.opened); got != 4 {
		t.Fatalf("opened %d keyed pools, want 4", got)
	}
	if !dbClosed(driver.opened[3]) {
		t.Fatal("the pool opened by the late caller must be closed")
	}
}
